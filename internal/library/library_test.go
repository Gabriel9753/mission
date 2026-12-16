package library

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"mission/internal/store"
)

func TestPublicSourcePolicy(t *testing.T) {
	for _, value := range []string{"127.0.0.1", "::1", "::ffff:192.168.1.4", "169.254.169.254", "100.64.1.1", "fc00::1", "64:ff9b::a00:1"} {
		if publicIP(netip.MustParseAddr(value)) {
			t.Errorf("nonpublic address allowed: %s", value)
		}
	}
	for _, value := range []string{"8.8.8.8", "2606:4700::1111"} {
		if !publicIP(netip.MustParseAddr(value)) {
			t.Errorf("public address rejected: %s", value)
		}
	}
}

func TestArxivUsesOriginalAbstract(t *testing.T) {
	link, err := sourceURL("https://arxiv.org/pdf/1706.03762v2.pdf")
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := arxivAbstract(link)
	if !ok || raw != "https://arxiv.org/abs/1706.03762v2" {
		t.Fatalf("unexpected abstract URL %q", raw)
	}
	page := `<title>Other title</title><meta name="citation_title" content="Paper title">
		<body><article>Navigation and unrelated text</article><blockquote class="abstract"><span>Abstract:</span> The test measures timing.</blockquote></body>`
	source, err := parsePage(strings.NewReader(page), true)
	if err != nil || source.Title != "Paper title" || source.Text != "The test measures timing." {
		t.Fatalf("wrong paper source: %+v, %v", source, err)
	}
}

func TestExtractsArticleWithoutPageChrome(t *testing.T) {
	page := `<title>Article</title><article>
		<div class="cookie-consent">Privacy preferences and platform terms.</div>
		<p>The project compared seasonal demand across twelve stations and found the largest increase at weekends.</p>
		</article><footer>Copyright</footer>`
	source, err := parsePage(strings.NewReader(page), false)
	if err != nil || !strings.Contains(source.Text, "twelve stations") || strings.Contains(source.Text, "Privacy") {
		t.Fatalf("article: %+v, %v", source, err)
	}
	stub := `<title>Article</title><meta name="description" content="Teaser">
		<body><div role="navigation">Main menu</div><h1>Article</h1><footer>Copyright</footer></body>`
	source, err = parsePage(strings.NewReader(stub), false)
	if err == nil || source.Text != "" || source.Description != "Teaser" {
		t.Fatalf("metadata-only page: %+v, %v", source, err)
	}
	structured := `<title>Article</title><script type="application/ld+json">
		{"@graph":[{"@type":"NewsArticle","articleBody":"The findings showed a substantial improvement in average travel times. The researchers collected observations over several months."}]}
		</script><div class="paywall">Subscribe</div>`
	source, err = parsePage(strings.NewReader(structured), false)
	if err != nil || !strings.Contains(source.Text, "observations over several months") {
		t.Fatalf("JSON-LD article: %+v, %v", source, err)
	}
}

func TestYouTubeUsesVideoInput(t *testing.T) {
	const watchURL = "https://www.youtube.com/watch?v=9hE5-98ZeCg"
	mock := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		switch req.URL.Path {
		case "/oembed":
			if req.URL.Host != "www.youtube.com" || req.URL.Query().Get("url") != watchURL {
				t.Fatalf("incorrect oEmbed URL: %s", req.URL)
			}
			return response(`{"title":"Testvideo","author_name":"Kanal","thumbnail_url":"https://i.ytimg.com/vi/9hE5-98ZeCg/hqdefault.jpg"}`), nil
		case "/models/mock:generateContent":
			var data struct{ Contents []googleContent }
			if err := json.NewDecoder(req.Body).Decode(&data); err != nil {
				t.Fatal(err)
			}
			parts := data.Contents[0].Parts
			if len(parts) != 2 || parts[1].FileData == nil || parts[1].FileData.URI != watchURL || parts[1].FileData.Mime != "video/mp4" ||
				strings.Contains(parts[0].Text, "Testvideo") {
				t.Fatalf("missing actual video input: %+v", parts)
			}
			return response(`{"candidates":[{"content":{"parts":[{"text":"Das Video erklärt den Versuchsaufbau. Es zeigt die einzelnen Messschritte."}]}}]}`), nil
		default:
			t.Fatalf("unexpected request: %s", req.URL)
			return nil, nil
		}
	})}
	for _, address := range []string{"https://youtu.be/9hE5-98ZeCg?t=30", "https://m.youtube.com/shorts/9hE5-98ZeCg", watchURL, "https://www.youtube-nocookie.com/embed/9hE5-98ZeCg"} {
		source, err := readWebSource(context.Background(), mock, address)
		if err != nil || source.VideoURL != watchURL || source.Title != "Testvideo" || source.Text != "" ||
			source.ThumbnailURL != "https://i.ytimg.com/vi/9hE5-98ZeCg/hqdefault.jpg" {
			t.Fatalf("video source for %s: %+v, %v", address, source, err)
		}
	}
	client := newProvider(store.GoogleAI, "https://mock.invalid")
	client.http = mock
	summary, err := client.summary(context.Background(), store.SourceJob{VideoURL: watchURL, Model: "mock", Name: "Testvideo"}, nil)
	if err != nil || !strings.Contains(summary, "Messschritte") {
		t.Fatalf("video summary: %s, %v", summary, err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (run roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return run(r) }

func response(text string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(text)), Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}}
}

func TestLibraryPipeline(t *testing.T) {
	if os.Getenv("MISSION_LIBRARY_INTEGRATION") != "1" {
		t.Skip("isolated PostgreSQL integration test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	admin, err := pgxpool.New(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := "mission_library_" + strings.ToLower(rand.Text())
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	config, err := pgxpool.ParseConfig("")
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var account int64
	if err = db.QueryRow(ctx, "INSERT INTO accounts(username,password_hash) VALUES ('library-test','\\x00') RETURNING id").Scan(&account); err != nil {
		t.Fatal(err)
	}
	planner := store.Planner{DB: db}
	key := "fixture-pass"
	configured := store.AISettings{SummaryProvider: store.OpenRouter, EmbeddingProvider: store.OpenRouter, SummaryModel: "mock-abstract", EmbeddingModel: "mock-embed"}
	if err = planner.SaveAISettings(ctx, account, configured, map[store.AIProvider]string{store.OpenRouter: key}); err != nil {
		t.Fatal(err)
	}
	s := New(planner)
	var cover bytes.Buffer
	if err := png.Encode(&cover, image.NewRGBA(image.Rect(0, 0, 80, 60))); err != nil {
		t.Fatal(err)
	}
	s.web = &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() == "https://arxiv.org/cover.png" {
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(cover.Bytes()))}, nil
		}
		if req.URL.String() != "https://arxiv.org/abs/1706.03762" {
			t.Errorf("unexpected resource: %s", req.URL)
		}
		return response(`<meta name="citation_title" content="Beispielarbeit"><meta property="og:image" content="/cover.png">
			<blockquote class="abstract">Abstract: A comparison of public transport schedules.</blockquote>`), nil
	})}
	router := s.providers[store.OpenRouter]
	router.http = &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "Bearer "+key {
			t.Error("missing authorization")
		}
		switch req.URL.Path {
		case "/api/v1/chat/completions":
			payload, _ := io.ReadAll(req.Body)
			if !strings.Contains(string(payload), "deutschen Abstract") {
				t.Error("missing language instruction")
			}
			return response(`{"choices":[{"message":{"content":"Die Arbeit vergleicht Fahrpläne. Sie evaluiert deren zeitliche Abstimmung."}}]}`), nil
		case "/api/v1/embeddings":
			var input struct{ Input []string }
			if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
				t.Error(err)
			}
			items := make([]map[string]any, len(input.Input))
			for i, value := range input.Input {
				vector := []int{0, 3}
				if strings.Contains(value, "Umrichter") || value == "Antrieb" {
					vector = []int{4, 0}
				}
				items[i] = map[string]any{"index": i, "embedding": vector}
			}
			data, _ := json.Marshal(map[string]any{"data": items})
			return response(string(data)), nil
		default:
			t.Errorf("unexpected OpenRouter call %s", req.URL.Path)
			return &http.Response{StatusCode: 404, Body: http.NoBody}, nil
		}
	})}
	s.providers[store.OpenRouter] = router
	idea, err := planner.SaveIdea(ctx, account, 0, "https://arxiv.org/pdf/1706.03762", nil, nil, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}
	if done, err := s.processSources(ctx); !done || err != nil {
		t.Fatalf("source: %v, %v", done, err)
	}
	if done, err := s.processSummaries(ctx); !done || err != nil {
		t.Fatalf("abstract: %v, %v", done, err)
	}
	idea, err = planner.Idea(ctx, account, idea.ID)
	if err != nil || idea.Link == nil || idea.Link.Title != "Beispielarbeit" || !strings.Contains(idea.Link.Summary, "Fahrpläne") ||
		!idea.Link.Thumbnail || idea.Link.ThumbnailPending {
		t.Fatalf("unexpected idea data: %+v, %v", idea, err)
	}
	thumbnail, err := planner.IdeaThumbnail(ctx, account, idea.ID)
	if err != nil || http.DetectContentType(thumbnail) != "image/jpeg" {
		t.Fatalf("unexpected thumbnail: %d bytes, %v", len(thumbnail), err)
	}
	if _, err := planner.IdeaThumbnail(ctx, account+1, idea.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("thumbnail did not respect idea ownership: %v", err)
	}
	if _, err := db.Exec(ctx, "UPDATE idea_links SET thumbnail=NULL,thumbnail_checked=false WHERE idea_id=$1", idea.ID); err != nil {
		t.Fatal(err)
	}
	if done, err := s.processSources(ctx); !done || err != nil {
		t.Fatalf("backfill: %v, %v", done, err)
	}
	backfilled, err := planner.Idea(ctx, account, idea.ID)
	if err != nil || backfilled.Link == nil || !backfilled.Link.Thumbnail || backfilled.Link.ThumbnailPending ||
		backfilled.Link.Summary != idea.Link.Summary || backfilled.Link.SummaryPending {
		t.Fatalf("thumbnail backfill modified the processed source: %+v, %v", backfilled.Link, err)
	}
	idea, err = planner.SaveIdea(ctx, account, idea.ID, idea.Body, []store.IdeaUpload{
		{Name: "Protokoll.pdf", Mime: "application/pdf", Data: []byte("%PDF-1.4")},
	}, nil, pgtype.UUID{})
	if err != nil || len(idea.Files) != 1 {
		t.Fatalf("PDF attachment: %+v, %v", idea, err)
	}
	if err = planner.SavePDFText(ctx, idea.Files[0].ID, "In diesem Dokument wurden Fahrpläne verglichen.", ""); err != nil {
		t.Fatal(err)
	}
	if done, err := s.processSummaries(ctx); !done || err != nil {
		t.Fatalf("PDF abstract: %v, %v", done, err)
	}
	idea, err = planner.Idea(ctx, account, idea.ID)
	if err != nil || len(idea.Files) != 1 || !strings.Contains(idea.Files[0].Summary, "Fahrpläne") {
		t.Fatalf("PDF abstract was not persisted: %+v, %v", idea.Files, err)
	}
	if _, err = planner.SaveTask(ctx, account, store.Task{Title: "Wartung", Notes: "Umrichter für Labor auswählen."}, nil, false); err != nil {
		t.Fatal(err)
	}
	if done, err := s.processEmbeddings(ctx); !done || err != nil {
		t.Fatalf("index: %v, %v", done, err)
	}
	q, err := s.QueryVector(ctx, account, "Antrieb")
	if err != nil {
		t.Fatal(err)
	}
	hits, err := planner.Search(ctx, account, "Antrieb", "all", "", 0, q)
	if err != nil || len(hits) != 1 || hits[0].Title != "Wartung" || !hits[0].Semantic {
		t.Fatalf("semantic hits: %+v, %v", hits, err)
	}
	overview, err := planner.IndexOverview(ctx, account, "ready", 0)
	if err != nil || len(overview.Documents) != 2 {
		t.Fatalf("index overview %+v, %v", overview, err)
	}

	// Keeping the model ID while switching providers must still retire the old vectors and refresh abstracts.
	configured.SummaryProvider, configured.EmbeddingProvider = store.GoogleAI, store.OpenAI
	if err = planner.SaveAISettings(ctx, account, configured, map[store.AIProvider]string{
		store.GoogleAI: "google-fixture", store.OpenAI: "openai-fixture",
	}); err != nil {
		t.Fatal(err)
	}
	active, err := planner.AISettings(ctx, account)
	if err != nil || active.Generation <= q.Generation || len(active.Keys) != 3 || active.EmbeddingKey != "openai-fixture" || active.SummaryKey != "google-fixture" {
		t.Fatalf("provider settings and index generation were not updated")
	}
	settingsJSON, err := json.Marshal(active)
	if err != nil || bytes.Contains(settingsJSON, []byte("google-fixture")) || bytes.Contains(settingsJSON, []byte("openai-fixture")) {
		t.Fatal("provider credentials must stay out of JSON settings")
	}
	hits, err = planner.Search(ctx, account, "Antrieb", "all", "", 0, q)
	if err != nil || len(hits) != 0 {
		t.Fatalf("old vectors still visible after provider switch: %+v, %v", hits, err)
	}
	google := s.providers[store.GoogleAI]
	sawWholeIdea := false
	google.http = &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("x-goog-api-key") != "google-fixture" || req.URL.Path != "/v1beta/models/mock-abstract:generateContent" {
			t.Error("wrong Google credentials or model")
		}
		payload, err := io.ReadAll(req.Body)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(payload, []byte("Stadtbus-Notiz")) {
			sawWholeIdea = true
			if !bytes.Contains(payload, []byte("image/jpeg")) {
				t.Error("whole-idea summary did not include the attached image")
			}
		}
		return response(`{"candidates":[{"content":{"parts":[{"text":"Gemini vergleicht Fahrpläne. Die Quelle belegt einen Unterschied."}]}}]}`), nil
	})}
	s.providers[store.GoogleAI] = google
	openAI := s.providers[store.OpenAI]
	openAI.http = &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.Header.Get("Authorization") != "Bearer openai-fixture" || req.URL.Path != "/v1/embeddings" {
			t.Error("wrong OpenAI credentials or endpoint")
		}
		var input struct{ Input []string }
		if err := json.NewDecoder(req.Body).Decode(&input); err != nil {
			t.Fatal(err)
		}
		items := make([]map[string]any, len(input.Input))
		for i := range items {
			items[i] = map[string]any{"index": i, "embedding": []int{0, 1, 0}}
		}
		data, _ := json.Marshal(map[string]any{"data": items})
		return response(string(data)), nil
	})}
	s.providers[store.OpenAI] = openAI
	if done, err := s.processSummaries(ctx); !done || err != nil {
		t.Fatalf("provider switch abstract: %v, %v", done, err)
	}
	idea, err = planner.Idea(ctx, account, idea.ID)
	if err != nil || idea.Link == nil || !strings.HasPrefix(idea.Link.Summary, "Gemini") {
		t.Fatalf("updated summary not persisted: %v", err)
	}
	if done, err := s.processEmbeddings(ctx); !done || err != nil {
		t.Fatalf("provider switch vectors: %v, %v", done, err)
	}
	q, err = s.QueryVector(ctx, account, "Fahrplan")
	if err != nil || len(q.Vector) != 3 || q.Generation != active.Generation {
		t.Fatalf("query vector belongs to the wrong provider: %v, %v", q, err)
	}
	if err = planner.Reindex(ctx, account, false); err != nil {
		t.Fatal(err)
	}
	hits, err = planner.Search(ctx, account, "Antrieb", "all", "", 0, q)
	if err != nil || len(hits) != 0 {
		t.Fatalf("stale vectors used after reindex: %+v, %v", hits, err)
	}

	video, err := planner.SaveIdea(ctx, account, 0, "https://youtu.be/9hE5-98ZeCg", nil, nil, pgtype.UUID{})
	if err != nil || len(video.Links) != 1 {
		t.Fatalf("video idea: %+v, %v", video.Links, err)
	}
	if err := planner.SaveLinkPreview(ctx, store.SourceJob{ID: video.Link.ID, URL: video.Body}, "Testvideo", "Kanal", "",
		"https://www.youtube.com/watch?v=9hE5-98ZeCg", "", nil); err != nil {
		t.Fatal(err)
	}
	// Finish the pending PDF from the provider switch first.
	if done, err := s.processSummaries(ctx); !done || err != nil {
		t.Fatalf("PDF after provider switch: %v, %v", done, err)
	}
	job, err := planner.NextSummary(ctx)
	if err != nil || job.ID != video.Link.ID || job.VideoURL == "" || job.Scan || job.Text != "" {
		t.Fatalf("incorrect video job: %+v, %v", job, err)
	}
	video, err = planner.Idea(ctx, account, video.ID)
	if err != nil || video.Link == nil || !video.Link.Video || !video.Link.VideoReady || !video.Link.SummaryPending {
		t.Fatalf("invalid pending state for video input: %+v, %v", video.Link, err)
	}
	if done, err := s.processSummaries(ctx); !done || err != nil {
		t.Fatalf("video abstract: %v, %v", done, err)
	}
	video, err = planner.Idea(ctx, account, video.ID)
	if err != nil || video.Link == nil || video.Link.Summary == "" || video.Link.SummaryPending {
		t.Fatalf("video abstract not saved: %+v, %v", video.Link, err)
	}

	note, err := planner.SaveIdea(ctx, account, 0, "Stadtbus-Notiz\n\n[[Skizze.png]]", []store.IdeaUpload{
		{Name: "Skizze.png", Mime: "image/png", Data: cover.Bytes()},
	}, nil, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}
	if err = planner.QueueIdeaSummary(ctx, account, note.ID); err != nil {
		t.Fatal(err)
	}
	if done, err := s.processSummaries(ctx); !done || err != nil {
		t.Fatalf("whole-idea summary: %v, %v", done, err)
	}
	note, err = planner.Idea(ctx, account, note.ID)
	if err != nil || !sawWholeIdea || !strings.HasPrefix(note.Summary, "Gemini") || note.SummaryPending || note.SummaryError != "" || !note.UpdatedAt.After(note.CreatedAt) {
		t.Fatalf("whole-idea summary was not saved: %+v, %v", note, err)
	}
	t.Run("multiple links survive edits", func(t *testing.T) {
		const first = "https://github.com/mostlygeek/llama-swap"
		const second = "https://www.scholar-inbox.com/conference/neurips/2026"
		const third = "https://example.org/new-source"
		titles := map[string]string{first: "llama-swap Projekt", second: "NeurIPS Konferenzübersicht", third: "Ergänzende Quelle"}
		s.web = &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
			title, ok := titles[req.URL.String()]
			if !ok {
				t.Fatalf("unexpected resource: %s", req.URL)
			}
			return response(`<meta property="og:title" content="` + title + `"><article><h1>` + title + `</h1><p>Ergänzende Informationen zu dieser Quelle stehen auf der Seite.</p></article>`), nil
		})}
		entry, err := planner.SaveIdea(ctx, account, 0, first+"\n\ndas\n\n"+first+"\n\nist\n\n"+second+"\n\nein Test", nil, nil, pgtype.UUID{})
		if err != nil || len(entry.Links) != 2 || entry.Links[0].URL != first || entry.Links[1].URL != second {
			t.Fatalf("distinct links: %+v, %v", entry.Links, err)
		}
		for range 2 {
			if done, err := s.processSources(ctx); !done || err != nil {
				t.Fatalf("source: %v, %v", done, err)
			}
		}
		loaded, err := planner.Idea(ctx, account, entry.ID)
		if err != nil || len(loaded.Links) != 2 || loaded.Links[0].Title != titles[first] || loaded.Links[1].Title != titles[second] {
			t.Fatalf("processed links: %+v, %v", loaded.Links, err)
		}
		hits, err := planner.Search(ctx, account, "Konferenzübersicht", "ideas", "idea", 0, store.QueryEmbedding{})
		if err != nil || len(hits) != 1 || hits[0].Ref != strconv.FormatInt(entry.ID, 10) {
			t.Fatalf("secondary source search: %+v, %v", hits, err)
		}
		edited, err := planner.SaveIdea(ctx, account, entry.ID, third+"\n\n"+second, nil, nil, pgtype.UUID{})
		if err != nil || len(edited.Links) != 2 || edited.Links[0].Processed ||
			edited.Links[1].ID != loaded.Links[1].ID || !edited.Links[1].Processed {
			t.Fatalf("retained and new links: %+v, %v", edited.Links, err)
		}
		if done, err := s.processSources(ctx); !done || err != nil {
			t.Fatalf("new source: %v, %v", done, err)
		}
		edited, err = planner.Idea(ctx, account, entry.ID)
		if err != nil || len(edited.Links) != 2 || edited.Links[0].Title != titles[third] || edited.Links[1].Title != titles[second] {
			t.Fatalf("after edit: %+v, %v", edited.Links, err)
		}
	})
}

func TestRedditFallback(t *testing.T) {
	client := &http.Client{Transport: roundTrip(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/oembed" {
			if req.URL.Host != "www.reddit.com" || req.URL.Query().Get("url") != "https://www.reddit.com/r/test/comments/abc/post/" {
				t.Fatalf("unexpected endpoint %s", req.URL)
			}
			return response(`{"html":"<blockquote><a>Ein Beitrag</a> in r/test</blockquote><script>hidden</script>"}`), nil
		}
		r := response("blocked")
		r.StatusCode = 403
		return r, nil
	})}
	preview, err := readWebSource(context.Background(), client, "https://old.reddit.com/r/test/comments/abc/post/?share_id=token")
	if err != nil || preview.Text != "Ein Beitrag in r/test" {
		t.Fatal(preview, err)
	}
	if _, err := readWebSource(context.Background(), client, "https://notreddit.com/r/test/comments/abc/post/"); err == nil {
		t.Fatal("unexpected preview")
	}
}
