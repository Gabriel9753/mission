package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type AIProvider string

const (
	OpenRouter AIProvider = "openrouter"
	GoogleAI   AIProvider = "google"
	OpenAI     AIProvider = "openai"
	Ollama     AIProvider = "ollama"
)

func (p AIProvider) Valid() bool {
	return p == OpenRouter || p == GoogleAI || p == OpenAI || p == Ollama
}

type AISettings struct {
	HasKey            bool                `json:"hasKey"`
	Keys              map[AIProvider]bool `json:"keys"`
	SummaryKey        string              `json:"-"`
	EmbeddingKey      string              `json:"-"`
	SummaryProvider   AIProvider          `json:"summaryProvider"`
	EmbeddingProvider AIProvider          `json:"embeddingProvider"`
	SummaryModel      string              `json:"summaryModel"`
	EmbeddingModel    string              `json:"embeddingModel"`
	OCR               bool                `json:"ocr"`
	Generation        int64               `json:"-"`
}

func (s Planner) AISettings(ctx context.Context, account int64) (AISettings, error) {
	var result AISettings
	err := s.DB.QueryRow(ctx, `SELECT
		COALESCE(a.summary_provider,'openrouter'), COALESCE(a.embedding_provider,'openrouter'),
		COALESCE(a.summary_model,''), COALESCE(a.embedding_model,''), COALESCE(a.ocr,false), COALESCE(a.generation,0),
		COALESCE(s.api_key,''), COALESCE(e.api_key,''),
		COALESCE((SELECT jsonb_object_agg(k.provider,true) FROM ai_credentials k WHERE k.account_id=$1),'{}'::jsonb)
		FROM (SELECT $1::bigint AS id) owner LEFT JOIN ai_settings a ON a.account_id=owner.id
		LEFT JOIN ai_credentials s ON s.account_id=owner.id AND s.provider=a.summary_provider
		LEFT JOIN ai_credentials e ON e.account_id=owner.id AND e.provider=a.embedding_provider`,
		account).Scan(&result.SummaryProvider, &result.EmbeddingProvider, &result.SummaryModel, &result.EmbeddingModel,
		&result.OCR, &result.Generation, &result.SummaryKey, &result.EmbeddingKey, &result.Keys)
	result.HasKey = result.Keys[OpenRouter]
	return result, err
}

func (s Planner) AIKey(ctx context.Context, account int64, provider AIProvider) (string, error) {
	var key string
	err := s.DB.QueryRow(ctx, "SELECT api_key FROM ai_credentials WHERE account_id=$1 AND provider=$2", account, provider).Scan(&key)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return key, err
}

func (s Planner) SaveAISettings(ctx context.Context, account int64, settings AISettings, keys map[AIProvider]string) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO ai_settings (account_id) VALUES ($1) ON CONFLICT DO NOTHING", account); err != nil {
			return err
		}
		var previous AISettings
		err := tx.QueryRow(ctx, `SELECT summary_provider,embedding_provider,summary_model,embedding_model,ocr
			FROM ai_settings WHERE account_id=$1 FOR UPDATE`, account).Scan(&previous.SummaryProvider, &previous.EmbeddingProvider,
			&previous.SummaryModel, &previous.EmbeddingModel, &previous.OCR)
		if err != nil {
			return err
		}
		changed := make(map[AIProvider]bool, len(keys))
		for provider, key := range keys {
			var result pgconn.CommandTag
			if key == "" {
				result, err = tx.Exec(ctx, "DELETE FROM ai_credentials WHERE account_id=$1 AND provider=$2", account, provider)
			} else {
				result, err = tx.Exec(ctx, `INSERT INTO ai_credentials (account_id,provider,api_key) VALUES ($1,$2,$3)
					ON CONFLICT (account_id,provider) DO UPDATE SET api_key=EXCLUDED.api_key WHERE ai_credentials.api_key<>EXCLUDED.api_key`,
					account, provider, key)
			}
			if err != nil {
				return err
			}
			changed[provider] = result.RowsAffected() > 0
		}
		rebuild := previous.EmbeddingProvider != settings.EmbeddingProvider || previous.EmbeddingModel != settings.EmbeddingModel ||
			changed[settings.EmbeddingProvider]
		if _, err = tx.Exec(ctx, `UPDATE ai_settings SET summary_provider=$2,embedding_provider=$3,
			summary_model=$4,embedding_model=$5,ocr=$6,generation=generation+CASE WHEN $7 THEN 1 ELSE 0 END
			WHERE account_id=$1`, account, settings.SummaryProvider, settings.EmbeddingProvider, settings.SummaryModel,
			settings.EmbeddingModel, settings.OCR, rebuild); err != nil {
			return err
		}
		if rebuild {
			if _, err = tx.Exec(ctx, "DELETE FROM search_embeddings WHERE account_id=$1", account); err != nil {
				return err
			}
		}
		if !changed[settings.SummaryProvider] && previous.SummaryProvider == settings.SummaryProvider &&
			previous.SummaryModel == settings.SummaryModel && previous.OCR == settings.OCR {
			return nil
		}
		// Failed summaries can be retried when credentials or OCR preferences change.
		if _, err = tx.Exec(ctx, `UPDATE idea_links SET summary_error='',summary_model='' WHERE summary_error<>'' AND
			idea_id IN (SELECT i.id FROM ideas i JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=i.account_id
				WHERE i.account_id=$1 AND access.can_edit)`, account); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE idea_files SET summary_error='',summary_model='' WHERE summary_error<>'' AND
			idea_id IN (SELECT i.id FROM ideas i JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=i.account_id
				WHERE i.account_id=$1 AND access.can_edit)`, account)
		return err
	})
}

type SourceJob struct {
	ID        int64
	URL       string
	VideoURL  string
	Name      string
	Text      string
	Key       string
	Model     string
	Provider  AIProvider
	Scan      bool
	Images    [][]byte
	WholeIdea bool
}

func (s Planner) NextLink(ctx context.Context) (SourceJob, error) {
	var job SourceJob
	err := s.DB.QueryRow(ctx, `SELECT l.id,l.url FROM idea_links l WHERE processed_at IS NULL ORDER BY id LIMIT 1`).Scan(&job.ID, &job.URL)
	return job, err
}

func (s Planner) NextLinkThumbnail(ctx context.Context) (SourceJob, error) {
	var job SourceJob
	err := s.DB.QueryRow(ctx, `SELECT id,url FROM idea_links
		WHERE processed_at IS NOT NULL AND NOT thumbnail_checked ORDER BY id LIMIT 1`).Scan(&job.ID, &job.URL)
	return job, err
}

func (s Planner) SaveLinkThumbnail(ctx context.Context, job SourceJob, thumbnail []byte) error {
	_, err := s.DB.Exec(ctx, `UPDATE idea_links SET thumbnail=$3,thumbnail_checked=true
		WHERE id=$1 AND url=$2 AND processed_at IS NOT NULL AND NOT thumbnail_checked`, job.ID, job.URL, thumbnail)
	return err
}

func (s Planner) NextPDF(ctx context.Context) (int64, []byte, error) {
	var id int64
	var data []byte
	err := s.DB.QueryRow(ctx, `SELECT id,data FROM idea_files WHERE mime='application/pdf' AND processed_at IS NULL ORDER BY id LIMIT 1`).Scan(&id, &data)
	return id, data, err
}

func (s Planner) SaveLinkPreview(ctx context.Context, job SourceJob, title, description, text, videoURL, problem string, thumbnail []byte) error {
	_, err := s.DB.Exec(ctx, `UPDATE idea_links SET title=$3,description=$4,source_text=$5,processed_at=now(),processing_error=$6,
		video_url=$7,summary_model='',summary_error='',thumbnail=COALESCE($8,thumbnail),thumbnail_checked=true
		WHERE id=$1 AND url=$2 AND processed_at IS NULL`, job.ID, job.URL, title, description, text, problem, videoURL, thumbnail)
	return err
}

func (s Planner) SavePDFText(ctx context.Context, id int64, text, problem string) error {
	_, err := s.DB.Exec(ctx, `UPDATE idea_files SET source_text=$2,processed_at=now(),processing_error=$3,
		summary_model='',summary_error='' WHERE id=$1`, id, text, problem)
	return err
}

func (s Planner) NextSummary(ctx context.Context) (SourceJob, error) {
	var job SourceJob
	err := s.DB.QueryRow(ctx, `SELECT sources.id,sources.url,sources.video_url,sources.name,sources.source_text,COALESCE(k.api_key,''),a.summary_model,a.summary_provider,
		sources.is_file AND sources.source_text='' FROM (
			SELECT l.id, i.account_id, l.url,l.video_url,l.title AS name,l.source_text,l.summary_model,l.summary_provider,l.processed_at,false AS is_file
			FROM idea_links l JOIN ideas i ON i.id=l.idea_id
			JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=i.account_id AND access.can_edit
			WHERE l.processed_at IS NOT NULL
			UNION ALL
			SELECT f.id,i.account_id,'','',f.name,f.source_text,f.summary_model,f.summary_provider,f.processed_at,true
			FROM idea_files f JOIN ideas i ON i.id=f.idea_id
			JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=i.account_id AND access.can_edit
			WHERE f.mime='application/pdf' AND f.processed_at IS NOT NULL
		) sources JOIN ai_settings a ON a.account_id=sources.account_id
		LEFT JOIN ai_credentials k ON k.account_id=a.account_id AND k.provider=a.summary_provider
		JOIN accounts u ON u.id=a.account_id AND u.disabled_at IS NULL
		WHERE (k.api_key IS NOT NULL OR a.summary_provider='ollama') AND a.summary_model<>''
		  AND (sources.summary_model<>a.summary_model OR sources.summary_provider<>a.summary_provider)
		  AND (sources.source_text<>'' OR sources.video_url<>'' AND a.summary_provider='google'
			OR sources.is_file AND a.ocr AND a.summary_provider<>'ollama')
		ORDER BY sources.processed_at,sources.id LIMIT 1`).Scan(&job.ID, &job.URL, &job.VideoURL, &job.Name, &job.Text, &job.Key, &job.Model, &job.Provider, &job.Scan)
	return job, err
}

func (s Planner) PDFForSummary(ctx context.Context, id int64) ([]byte, error) {
	var data []byte
	err := s.DB.QueryRow(ctx, "SELECT data FROM idea_files WHERE id=$1 AND mime='application/pdf'", id).Scan(&data)
	return data, err
}

func (s Planner) SaveSummary(ctx context.Context, job SourceJob, summary, problem string) error {
	if job.URL != "" {
		_, err := s.DB.Exec(ctx, `UPDATE idea_links l SET summary=CASE WHEN $5='' THEN $3 ELSE l.summary END,summary_model=$4,summary_error=$5,summary_provider=$8
			FROM ideas i JOIN ai_settings a ON a.account_id=i.account_id
			LEFT JOIN ai_credentials k ON k.account_id=a.account_id AND k.provider=a.summary_provider
			JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=i.account_id AND access.can_edit
			WHERE l.id=$1 AND l.url=$2 AND l.source_text=$6 AND i.id=l.idea_id
			AND a.summary_model=$4 AND COALESCE(k.api_key,'')=$7 AND a.summary_provider=$8 AND l.video_url=$9 AND l.processed_at IS NOT NULL`,
			job.ID, job.URL, summary, job.Model, problem, job.Text, job.Key, job.Provider, job.VideoURL)
		return err
	}
	_, err := s.DB.Exec(ctx, `UPDATE idea_files f SET summary=CASE WHEN $4='' THEN $2 ELSE f.summary END,summary_model=$3,summary_error=$4,summary_provider=$8
		FROM ideas i JOIN ai_settings a ON a.account_id=i.account_id
		LEFT JOIN ai_credentials k ON k.account_id=a.account_id AND k.provider=a.summary_provider
		JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=i.account_id AND access.can_edit
		WHERE f.id=$1 AND f.source_text=$5 AND i.id=f.idea_id AND a.summary_model=$3 AND COALESCE(k.api_key,'')=$6
		AND a.summary_provider=$8 AND f.processed_at IS NOT NULL AND (NOT $7::boolean OR a.ocr)`,
		job.ID, summary, job.Model, problem, job.Text, job.Key, job.Scan, job.Provider)
	return err
}
