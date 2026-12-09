package library

import (
	"context"
	"encoding/base64"
	"net/url"
	"slices"
	"strings"

	"mission/internal/store"
)

func googleResource(model string) string { return "models/" + strings.TrimPrefix(model, "models/") }

func googlePath(model, action string) string {
	return "/models/" + url.PathEscape(strings.TrimPrefix(model, "models/")) + ":" + action
}

func (o providerClient) googleModels(ctx context.Context, key string, embeddings bool) ([]Model, error) {
	method := "generateContent"
	if embeddings {
		method = "embedContent"
	}
	models := []Model{}
	params := url.Values{"pageSize": {"100"}}
	for {
		var page struct {
			Models []struct {
				Name        string
				DisplayName string   `json:"displayName"`
				Supported   []string `json:"supportedGenerationMethods"`
			}
			NextPageToken string `json:"nextPageToken"`
		}
		if err := o.request(ctx, "/models?"+params.Encode(), key, nil, &page); err != nil {
			return nil, err
		}
		for _, model := range page.Models {
			if slices.Contains(model.Supported, method) {
				models = append(models, Model{ID: strings.TrimPrefix(model.Name, "models/"), Name: model.DisplayName})
			}
		}
		if page.NextPageToken == "" || page.NextPageToken == params.Get("pageToken") {
			return models, nil
		}
		params.Set("pageToken", page.NextPageToken)
	}
}

type googlePart struct {
	Text       string      `json:"text,omitempty"`
	InlineData *googleData `json:"inlineData,omitempty"`
	FileData   *googleFile `json:"fileData,omitempty"`
	Thought    bool        `json:"thought,omitempty"`
}
type googleFile struct {
	URI  string `json:"fileUri"`
	Mime string `json:"mimeType"`
}
type googleData struct {
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}
type googleContent struct {
	Role  string       `json:"role,omitempty"`
	Parts []googlePart `json:"parts"`
}

func (o providerClient) googleSummary(ctx context.Context, job store.SourceJob, input string, pdf []byte) (string, error) {
	parts := []googlePart{{Text: input}}
	if len(pdf) > 0 {
		parts = append(parts, googlePart{InlineData: &googleData{MimeType: "application/pdf", Data: base64.StdEncoding.EncodeToString(pdf)}})
	}
	if job.VideoURL != "" {
		if !job.WholeIdea || job.Text == "" {
			parts[0].Text = "Fasse das beigefügte öffentliche Video anhand seiner Tonspur und sichtbaren Inhalte zusammen. Verwende nur Informationen aus dem Video."
		}
		parts = append(parts, googlePart{FileData: &googleFile{URI: job.VideoURL, Mime: "video/mp4"}})
	}
	for _, image := range job.Images {
		parts = append(parts, googlePart{InlineData: &googleData{MimeType: "image/jpeg", Data: base64.StdEncoding.EncodeToString(image)}})
	}
	data := map[string]any{
		"systemInstruction": googleContent{Parts: []googlePart{{Text: summaryInstruction}}},
		"contents":          []googleContent{{Role: "user", Parts: parts}},
		"generationConfig":  map[string]int{"maxOutputTokens": 2000},
	}
	var result struct {
		Candidates []struct{ Content googleContent }
	}
	if err := o.request(ctx, googlePath(job.Model, "generateContent"), job.Key, data, &result); err != nil {
		return "", err
	}
	if len(result.Candidates) == 0 {
		return "", nil
	}
	var texts []string
	for _, part := range result.Candidates[0].Content.Parts {
		if !part.Thought {
			texts = append(texts, part.Text)
		}
	}
	return strings.Join(texts, " "), nil
}

func (o providerClient) googleEmbed(ctx context.Context, key, model string, texts []string) ([][]float32, error) {
	type item struct {
		Model   string        `json:"model"`
		Content googleContent `json:"content"`
	}
	requests := make([]item, 0, len(texts))
	for _, text := range texts {
		requests = append(requests, item{Model: googleResource(model), Content: googleContent{Parts: []googlePart{{Text: text}}}})
	}
	if len(requests) == 1 {
		var result struct{ Embedding struct{ Values []float32 } }
		if err := o.request(ctx, googlePath(model, "embedContent"), key, requests[0], &result); err != nil {
			return nil, err
		}
		return [][]float32{result.Embedding.Values}, nil
	}
	var result struct{ Embeddings []struct{ Values []float32 } }
	if err := o.request(ctx, googlePath(model, "batchEmbedContents"), key, map[string]any{"requests": requests}, &result); err != nil {
		return nil, err
	}
	vectors := make([][]float32, 0, len(result.Embeddings))
	for _, emb := range result.Embeddings {
		vectors = append(vectors, emb.Values)
	}
	return vectors, nil
}
