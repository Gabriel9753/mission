package library

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"mission/internal/store"
)

type Service struct {
	store     store.Planner
	web       *http.Client
	providers map[store.AIProvider]providerClient
}

func New(planner store.Planner) *Service {
	return &Service{store: planner, web: publicWebClient(), providers: map[store.AIProvider]providerClient{
		store.OpenRouter: newProvider(store.OpenRouter, "https://openrouter.ai/api/v1"),
		store.GoogleAI:   newProvider(store.GoogleAI, "https://generativelanguage.googleapis.com/v1beta"),
		store.OpenAI:     newProvider(store.OpenAI, "https://api.openai.com/v1"),
	}}
}

func (s *Service) SetOllama(origin *url.URL) {
	s.providers[store.Ollama] = newProvider(store.Ollama, origin.String())
}

func (s *Service) HasOllama() bool {
	_, ok := s.providers[store.Ollama]
	return ok
}

func (s *Service) client(provider store.AIProvider) (providerClient, error) {
	client, ok := s.providers[provider]
	if !ok {
		return providerClient{}, errors.New("Ollama ist auf dem Mission-Server noch nicht eingerichtet.")
	}
	return client, nil
}

func (s *Service) Models(ctx context.Context, provider store.AIProvider, key string, embeddings bool) ([]Model, error) {
	client, err := s.client(provider)
	if err != nil {
		return nil, err
	}
	if (provider == store.GoogleAI || provider == store.OpenAI) && key == "" {
		return nil, errors.New("Gib zuerst den API-Schlüssel für diesen Anbieter ein.")
	}
	return client.models(ctx, key, embeddings)
}

func (s *Service) Run(ctx context.Context) {
	go s.loop(ctx, s.processSources)
	go s.loop(ctx, s.processSummaries)
	go s.loop(ctx, s.processEmbeddings)
}

func (s *Service) loop(ctx context.Context, process func(context.Context) (bool, error)) {
	delay := time.NewTimer(0)
	defer delay.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-delay.C:
			didWork, err := process(ctx)
			if err != nil && !errors.Is(err, context.Canceled) {
				slog.Warn("Mission konnte einen Hintergrundauftrag nicht abschließen", "error", err)
			}
			wait := 4 * time.Second
			if didWork && err == nil {
				wait = time.Second
			}
			delay.Reset(wait)
		}
	}
}

func problem(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func (s *Service) processSources(ctx context.Context) (bool, error) {
	id, pdf, err := s.store.NextPDF(ctx)
	switch {
	case err == nil:
		text, cause := extractPDF(ctx, pdf)
		return true, s.store.SavePDFText(ctx, id, text, problem(cause))
	case !errors.Is(err, pgx.ErrNoRows):
		return false, err
	}
	link, err := s.store.NextLink(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.backfillThumbnail(ctx)
	}
	if err != nil {
		return false, err
	}
	source, cause := readWebSource(ctx, s.web, link.URL)
	thumbnail := readThumbnail(ctx, s.web, source.ThumbnailURL)
	return true, s.store.SaveLinkPreview(ctx, link, source.Title, source.Description, source.Text, source.VideoURL, problem(cause), thumbnail)
}

func (s *Service) backfillThumbnail(ctx context.Context) (bool, error) {
	link, err := s.store.NextLinkThumbnail(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	source, _ := readWebSource(ctx, s.web, link.URL)
	return true, s.store.SaveLinkThumbnail(ctx, link, readThumbnail(ctx, s.web, source.ThumbnailURL))
}

func (s *Service) processSummaries(ctx context.Context) (bool, error) {
	if handled, err := s.processIdeaSummary(ctx); handled || err != nil {
		return handled, err
	}
	job, err := s.store.NextSummary(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var pdf []byte
	if job.Scan {
		pdf, err = s.store.PDFForSummary(ctx, job.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
	}
	client, cause := s.client(job.Provider)
	var summary string
	if cause == nil {
		summary, cause = client.summary(ctx, job, pdf)
	}
	if job.VideoURL != "" && (errors.Is(cause, errProviderRequest) || errors.Is(cause, errEmptySummary)) {
		cause = errors.New("Gemini konnte das Video nicht analysieren. Prüfe, ob es öffentlich ist und das Modell Videoinhalte unterstützt.")
	}
	return true, s.store.SaveSummary(ctx, job, summary, problem(cause))
}

func (s *Service) processEmbeddings(ctx context.Context) (bool, error) {
	jobs, err := s.store.NextEmbeddings(ctx)
	if err != nil || len(jobs) == 0 {
		return false, err
	}
	for len(jobs) > 0 {
		first := jobs[0]
		var batch []store.EmbeddingJob
		var texts []string
		for _, job := range jobs {
			if job.Account != first.Account {
				break
			}
			batch = append(batch, job)
			texts = append(texts, job.Text)
		}
		client, cause := s.client(first.Provider)
		var vectors [][]float32
		if cause == nil {
			vectors, cause = client.embed(ctx, first.Key, first.Model, texts)
		}
		if err := s.store.SaveEmbeddings(ctx, batch, vectors, problem(cause)); err != nil {
			return true, err
		}
		jobs = jobs[len(batch):]
	}
	return true, nil
}

func (s *Service) QueryVector(ctx context.Context, account int64, query string) (store.QueryEmbedding, error) {
	options, err := s.store.AISettings(ctx, account)
	if err != nil || options.EmbeddingModel == "" || options.EmbeddingProvider != store.Ollama && options.EmbeddingKey == "" {
		return store.QueryEmbedding{}, err
	}
	client, err := s.client(options.EmbeddingProvider)
	if err != nil {
		return store.QueryEmbedding{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2800*time.Millisecond)
	defer cancel()
	vectors, err := client.embed(ctx, options.EmbeddingKey, options.EmbeddingModel, []string{query})
	if err != nil {
		return store.QueryEmbedding{}, err
	}
	return store.QueryEmbedding{Vector: vectors[0], Model: options.EmbeddingModel, Generation: options.Generation}, nil
}
