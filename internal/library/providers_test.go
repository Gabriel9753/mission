package library

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"mission/internal/store"
)

func TestGoogleAIAdapter(t *testing.T) {
	const key = "test-google-key"
	client := newProvider(store.GoogleAI, "https://google.example/v1beta")
	client.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("x-goog-api-key") != key || r.Header.Get("Authorization") != "" || strings.Contains(r.URL.String(), key) {
			t.Error("Gemini key must be sent only in x-goog-api-key")
		}
		switch r.URL.Path {
		case "/v1beta/models":
			if r.URL.Query().Has("pageToken") {
				return response(`{"models":[{"name":"models/gemini-embed","supportedGenerationMethods":["embedContent"]}]}`), nil
			}
			return response(`{"models":[{"name":"models/gemini-text","displayName":"Gemini text","supportedGenerationMethods":["generateContent"]}],"nextPageToken":"test"}`), nil
		case "/v1beta/models/gemini-text:generateContent":
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"systemInstruction"`) || !strings.Contains(string(body), `"inlineData":{"mimeType":"application/pdf","data":"cGRm"}`) {
				t.Error("Gemini system instructions or inline PDF missing")
			}
			return response(`{"candidates":[{"content":{"parts":[{"thought":true,"text":"internal reasoning"},{"text":"Die Quelle untersucht Daten. Sie vergleicht zwei Verfahren."}]}}]}`), nil
		case "/v1beta/models/gemini-embed:embedContent":
			return response(`{"embedding":{"values":[3,4]}}`), nil
		case "/v1beta/models/gemini-embed:batchEmbedContents":
			body, _ := io.ReadAll(r.Body)
			if strings.Count(string(body), `"model":"models/gemini-embed"`) != 2 {
				t.Error("Both batch entries need the model resource")
			}
			return response(`{"embeddings":[{"values":[1,0]},{"values":[0,2]}]}`), nil
		default:
			t.Fatalf("Unexpected Google endpoint %s", r.URL.Path)
			return nil, nil
		}
	})
	ctx := t.Context()
	chat, err := client.models(ctx, key, false)
	if err != nil || len(chat) != 1 || chat[0].ID != "gemini-text" {
		t.Fatalf("text model list: %v, %v", chat, err)
	}
	embeddings, err := client.models(ctx, key, true)
	if err != nil || len(embeddings) != 1 || embeddings[0].ID != "gemini-embed" {
		t.Fatalf("embedding model list: %v, %v", embeddings, err)
	}
	text, err := client.summary(ctx, store.SourceJob{Key: key, Model: "models/gemini-text"}, []byte("pdf"))
	if err != nil || !strings.HasPrefix(text, "Die Quelle") {
		t.Fatalf("abstract: %q, %v", text, err)
	}
	single, err := client.embed(ctx, key, "gemini-embed", []string{"search"})
	if err != nil || len(single) != 1 || single[0][1] != .8 {
		t.Fatalf("query embedding: %v, %v", single, err)
	}
	batch, err := client.embed(ctx, key, "gemini-embed", []string{"first", "second"})
	if err != nil || len(batch) != 2 || batch[1][1] != 1 {
		t.Fatalf("document embeddings: %v, %v", batch, err)
	}
}

func TestOpenAIAdapter(t *testing.T) {
	const key = "test-openai-key"
	client := newProvider(store.OpenAI, "https://openai.example/v1")
	client.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "Bearer "+key || r.Header.Get("x-goog-api-key") != "" {
			t.Error("Wrong OpenAI authentication header")
		}
		switch r.URL.Path {
		case "/v1/models":
			return response(`{"data":[{"id":"gpt-test"},{"id":"gpt-test-realtime"},{"id":"text-embedding-test"}]}`), nil
		case "/v1/responses":
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"store":false`) || !strings.Contains(string(body), `"file_data":"data:application/pdf;base64,cGRm"`) {
				t.Error("OpenAI PDF input or opt-out missing")
			}
			return response(`{"output":[{"type":"reasoning"},{"type":"message","content":[{"type":"output_text","text":"Zwei Sätze. Ein Ergebnis."}]}]}`), nil
		case "/v1/embeddings":
			return response(`{"data":[{"index":1,"embedding":[0,9]},{"index":0,"embedding":[9,0]}]}`), nil
		default:
			t.Fatalf("Unexpected OpenAI endpoint %s", r.URL.Path)
			return nil, nil
		}
	})
	ctx := t.Context()
	names, err := client.models(ctx, key, false)
	if err != nil || len(names) != 1 || names[0].ID != "gpt-test" {
		t.Fatalf("OpenAI model list: %v, %v", names, err)
	}
	text, err := client.summary(ctx, store.SourceJob{Key: key, Model: "gpt-test", Name: "Test.pdf"}, []byte("pdf"))
	if err != nil || text != "Zwei Sätze. Ein Ergebnis." {
		t.Fatalf("OpenAI abstract: %q, %v", text, err)
	}
	batch, err := client.embed(ctx, key, "text-embedding-test", []string{"first", "second"})
	if err != nil || len(batch) != 2 || batch[0][0] != 1 || batch[1][1] != 1 {
		t.Fatalf("OpenAI index ordering: %v, %v", batch, err)
	}
}

func TestOllamaAdapter(t *testing.T) {
	client := newProvider(store.Ollama, "http://ollama.example:11434")
	client.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("Authorization") != "" || r.Header.Get("x-goog-api-key") != "" {
			t.Error("Cloud credential sent to Ollama")
		}
		switch r.URL.Path {
		case "/api/tags":
			return response(`{"models":[{"name":"fixture:latest"}]}`), nil
		case "/api/chat":
			body, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(body), `"stream":false`) {
				t.Error("Ollama must use a non-streaming response")
			}
			return response(`{"message":{"content":"Lokaler Abstract. Zwei Sätze."}}`), nil
		case "/api/embed":
			return response(`{"embeddings":[[0,6]]}`), nil
		default:
			t.Fatalf("Unexpected Ollama endpoint %s", r.URL.Path)
			return nil, nil
		}
	})
	ctx := t.Context()
	names, err := client.models(ctx, "", true)
	if err != nil || len(names) != 1 || names[0].ID != "fixture:latest" {
		t.Fatalf("Ollama models: %v, %v", names, err)
	}
	text, err := client.summary(ctx, store.SourceJob{Key: "unused", Model: "fixture:latest"}, nil)
	if err != nil || !strings.HasPrefix(text, "Lokaler Abstract") {
		t.Fatalf("Ollama abstract: %q, %v", text, err)
	}
	vectors, err := client.embed(ctx, "unused", "fixture:latest", []string{"notes"})
	if err != nil || len(vectors) != 1 || vectors[0][1] != 1 {
		t.Fatalf("Ollama vectors: %v, %v", vectors, err)
	}
}
