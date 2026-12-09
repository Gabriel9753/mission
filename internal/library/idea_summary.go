package library

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"mission/internal/store"
)

func (s *Service) processIdeaSummary(ctx context.Context) (bool, error) {
	job, err := s.store.NextIdeaSummary(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	settings, err := s.store.AISettings(ctx, job.Account)
	if err != nil {
		return false, err
	}
	client, cause := s.client(settings.SummaryProvider)
	if cause != nil || settings.SummaryModel == "" || settings.SummaryProvider != store.Ollama && settings.SummaryKey == "" {
		return true, s.store.FinishIdeaSummary(ctx, job, "", "Richte zuerst ein Modell für Zusammenfassungen unter KI und Suche ein.")
	}
	source := store.SourceJob{
		Name: "Idee mit ihren Quellen und Anhängen", Text: store.ClipText(job.Material(), 32000), WholeIdea: true,
		Model: settings.SummaryModel, Key: settings.SummaryKey, Provider: settings.SummaryProvider,
	}
	if settings.SummaryProvider == store.GoogleAI {
		source.VideoURL = job.VideoURL
	}
	images, err := s.store.IdeaSummaryImages(ctx, job)
	if err != nil {
		return false, err
	}
	for _, image := range images {
		if converted := prepareThumbnail(image); len(converted) > 0 {
			source.Images = append(source.Images, converted)
		}
	}
	var pdf []byte
	if job.ScanID != 0 && settings.OCR && settings.SummaryProvider != store.Ollama {
		pdf, err = s.store.PDFForSummary(ctx, job.ScanID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
	}
	if source.Text == "" && source.VideoURL == "" && len(source.Images) == 0 && len(pdf) == 0 {
		return true, s.store.FinishIdeaSummary(ctx, job, "", "Für diese Idee sind noch keine auswertbaren Inhalte verfügbar.")
	}
	summary, cause := client.summary(ctx, source, pdf)
	return true, s.store.FinishIdeaSummary(ctx, job, summary, problem(cause))
}
