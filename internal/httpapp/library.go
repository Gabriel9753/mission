package httpapp

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"mission/internal/store"
)

var modelID = regexp.MustCompile(`^[a-zA-Z0-9/._:~\-]{0,180}$`)
var googleModelID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._\-]{0,179}$`)

func aiRead(p planRequest) {
	settings, err := p.store.AISettings(p.r.Context(), p.account)
	p.answer(struct {
		store.AISettings
		OllamaAvailable bool `json:"ollamaAvailable"`
	}{settings, p.library.HasOllama()}, err)
}

func validAIKey(value string) bool {
	return len(value) <= 512 && strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) < 0
}

func normalizeModel(provider store.AIProvider, value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value != "" && provider == store.GoogleAI {
		value = strings.TrimPrefix(value, "models/")
		return value, googleModelID.MatchString(value)
	}
	return value, modelID.MatchString(value)
}

func aiSave(p planRequest) {
	var input struct {
		Key               *string                     `json:"key"`
		Keys              map[store.AIProvider]string `json:"keys"`
		SummaryProvider   store.AIProvider            `json:"summaryProvider"`
		EmbeddingProvider store.AIProvider            `json:"embeddingProvider"`
		SummaryModel      string                      `json:"summaryModel"`
		EmbeddingModel    string                      `json:"embeddingModel"`
		OCR               bool                        `json:"ocr"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if input.Key != nil {
		if input.Keys == nil {
			input.Keys = make(map[store.AIProvider]string)
		}
		input.Keys[store.OpenRouter] = *input.Key
	}
	for provider, key := range input.Keys {
		key = strings.TrimSpace(key)
		if !provider.Valid() || provider == store.Ollama || !validAIKey(key) {
			p.invalid("Prüfe die API-Schlüssel und ihre Anbieter.")
			return
		}
		input.Keys[provider] = key
	}
	if input.SummaryProvider == "" || input.EmbeddingProvider == "" {
		current, err := p.store.AISettings(p.r.Context(), p.account)
		if err != nil {
			p.answer(nil, err)
			return
		}
		if input.SummaryProvider == "" {
			input.SummaryProvider = current.SummaryProvider
		}
		if input.EmbeddingProvider == "" {
			input.EmbeddingProvider = current.EmbeddingProvider
		}
	}
	if !input.SummaryProvider.Valid() || !input.EmbeddingProvider.Valid() {
		p.invalid("Wähle einen gültigen KI-Anbieter.")
		return
	}
	summary, summaryOK := normalizeModel(input.SummaryProvider, input.SummaryModel)
	embedding, embeddingOK := normalizeModel(input.EmbeddingProvider, input.EmbeddingModel)
	if !summaryOK || !embeddingOK {
		p.invalid("Prüfe die Modellkennungen.")
		return
	}
	settings := store.AISettings{SummaryProvider: input.SummaryProvider, EmbeddingProvider: input.EmbeddingProvider,
		SummaryModel: summary, EmbeddingModel: embedding, OCR: input.OCR && input.SummaryProvider != store.Ollama}
	if err := p.store.SaveAISettings(p.r.Context(), p.account, settings, input.Keys); err != nil {
		p.answer(nil, err)
		return
	}
	aiRead(p)
}

func aiModels(p planRequest) {
	ctx := p.r.Context()
	var input struct {
		Provider store.AIProvider `json:"provider"`
		Kind     string           `json:"kind"`
		Key      string           `json:"key"`
	}
	if p.r.Method == http.MethodPost {
		if !decode(p.w, p.r, &input) {
			return
		}
	} else {
		input.Kind = p.r.URL.Query().Get("kind")
		input.Provider = store.AIProvider(p.r.URL.Query().Get("provider"))
	}
	if input.Provider == "" {
		input.Provider = store.OpenRouter
	}
	input.Key = strings.TrimSpace(input.Key)
	if !input.Provider.Valid() || !validAIKey(input.Key) || input.Kind != "summary" && input.Kind != "embedding" {
		p.invalid("Wähle einen gültigen KI-Anbieter.")
		return
	}
	key := input.Key
	if key == "" && input.Provider != store.Ollama {
		var err error
		key, err = p.store.AIKey(ctx, p.account, input.Provider)
		if err != nil {
			p.answer(nil, err)
			return
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 5500*time.Millisecond)
	defer cancel()
	models, err := p.library.Models(ctx, input.Provider, key, input.Kind == "embedding")
	if err != nil {
		writeError(p.w, http.StatusBadGateway, err.Error())
		return
	}
	p.answer(models, nil)
}

func aiIndex(p planRequest) {
	params := p.r.URL.Query()
	state := params.Get("state")
	offset, _ := strconv.Atoi(params.Get("offset"))
	if offset < 0 || offset > 200000 || state != "" && state != "waiting" && state != "failed" && state != "ready" {
		p.invalid("Prüfe Suchbegriff und Filter.")
		return
	}
	index, err := p.store.IndexOverview(p.r.Context(), p.account, state, offset)
	p.answer(index, err)
}

func aiReindex(p planRequest) {
	var input struct {
		Retry bool `json:"retry"`
	}
	if decode(p.w, p.r, &input) {
		p.answer(nil, p.store.Reindex(p.r.Context(), p.account, input.Retry))
	}
}

func searchRead(p planRequest) {
	values := p.r.URL.Query()
	collection, ok := ideaCollectionScope(p)
	if !ok {
		return
	}
	query := strings.TrimSpace(values.Get("q"))
	scope, kind := values.Get("scope"), values.Get("kind")
	if scope == "" {
		scope = "all"
	}
	offset, _ := strconv.Atoi(values.Get("offset"))
	if len(query) > 512 || offset < 0 || offset > 200000 || scope != "all" && scope != "ideas" && scope != "archive" ||
		kind != "" && kind != "idea" && kind != "task" && kind != "goal" && kind != "review" {
		p.invalid("Prüfe Suchbegriff und Filter.")
		return
	}
	if query == "" {
		p.answer(map[string]any{"hits": []store.SearchHit{}, "hybrid": false}, nil)
		return
	}
	var vector store.QueryEmbedding
	if values.Get("textOnly") != "1" {
		vector, _ = p.library.QueryVector(p.r.Context(), p.account, query)
	}
	hits, err := p.store.SearchCollection(p.r.Context(), p.account, query, scope, kind, offset, vector, collection)
	p.answer(map[string]any{"hits": hits, "hybrid": len(vector.Vector) > 0}, err)
}
