package store

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type EmbeddingJob struct {
	Account     int64
	Key         string
	Model       string
	Provider    AIProvider
	Generation  int64
	Kind        string
	Ref         string
	Fingerprint string
	Text        string
}

const currentEmbedding = `e.account_id=d.account_id AND e.kind=d.kind AND e.ref=d.ref AND e.fingerprint=d.fingerprint
	AND e.model=a.embedding_model AND e.generation=a.generation`

const authorSearchAccess = `(d.kind<>'idea' OR EXISTS (
	SELECT 1 FROM accessible_ideas access WHERE access.account_id=d.account_id
		AND access.idea_id=CASE WHEN d.kind='idea' THEN d.ref::bigint END))`

func (s Planner) NextEmbeddings(ctx context.Context) ([]EmbeddingJob, error) {
	rows, err := s.DB.Query(ctx, `SELECT d.account_id,COALESCE(k.api_key,''),a.embedding_model,a.embedding_provider,a.generation,d.kind,d.ref,d.fingerprint,
		left(concat_ws(E'\n',d.title,d.details,d.source_text),4000)
	FROM mission_search_documents d JOIN ai_settings a ON a.account_id=d.account_id
	LEFT JOIN ai_credentials k ON k.account_id=a.account_id AND k.provider=a.embedding_provider
	JOIN accounts u ON u.id=d.account_id AND u.disabled_at IS NULL
	LEFT JOIN search_embeddings e ON `+currentEmbedding+`
	WHERE (k.api_key IS NOT NULL OR a.embedding_provider='ollama') AND a.embedding_model<>'' AND e.ref IS NULL
	AND `+authorSearchAccess+` ORDER BY d.account_id,d.kind,d.ref LIMIT 12`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[EmbeddingJob])
}

func (s Planner) SaveEmbeddings(ctx context.Context, jobs []EmbeddingJob, vectors [][]float32, problem string) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		for i, job := range jobs {
			var vector []float32
			if len(vectors) > 0 {
				vector = vectors[i]
			}
			_, err := tx.Exec(ctx, `INSERT INTO search_embeddings (account_id,kind,ref,fingerprint,model,generation,embedding,error)
				SELECT account_id,$2,$3,$4,$5,$6,$7,$8 FROM ai_settings
				WHERE account_id=$1 AND embedding_model=$5 AND generation=$6 AND embedding_provider=$9
				ON CONFLICT (account_id,kind,ref) DO UPDATE SET fingerprint=EXCLUDED.fingerprint, model=EXCLUDED.model,
				generation=EXCLUDED.generation, embedding=EXCLUDED.embedding,error=EXCLUDED.error,processed_at=now()
				WHERE search_embeddings.generation<=EXCLUDED.generation`, job.Account, job.Kind, job.Ref, job.Fingerprint, job.Model, job.Generation, vector, problem, job.Provider)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

func (s Planner) Reindex(ctx context.Context, account int64, retry bool) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if !retry {
			if _, err := tx.Exec(ctx, "UPDATE ai_settings SET generation=generation+1 WHERE account_id=$1", account); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "DELETE FROM search_embeddings WHERE account_id=$1 AND (NOT $2::boolean OR error<>'')", account, retry)
		return err
	})
}

type IndexCount struct {
	Kind   string `json:"kind"`
	Total  int    `json:"total"`
	Ready  int    `json:"ready"`
	Failed int    `json:"failed"`
}
type IndexedDocument struct {
	Kind  string `json:"kind"`
	Ref   string `json:"ref"`
	Title string `json:"title"`
	State string `json:"state"`
	Error string `json:"error"`
}
type IndexOverview struct {
	Counts    []IndexCount      `json:"counts"`
	Documents []IndexedDocument `json:"documents"`
}

func (s Planner) IndexOverview(ctx context.Context, account int64, state string, offset int) (IndexOverview, error) {
	join := ` FROM mission_search_documents d LEFT JOIN ai_settings a ON a.account_id=d.account_id
		LEFT JOIN search_embeddings e ON ` + currentEmbedding + ` WHERE d.account_id=$1 AND ` + authorSearchAccess
	rows, err := s.DB.Query(ctx, `SELECT d.kind,count(*)::int,count(e.embedding)::int,count(*) FILTER(WHERE e.error<>'')::int`+join+
		" GROUP BY d.kind ORDER BY d.kind", account)
	if err != nil {
		return IndexOverview{}, err
	}
	counts, err := pgx.CollectRows(rows, pgx.RowToStructByPos[IndexCount])
	if err != nil {
		return IndexOverview{}, err
	}
	rows, err = s.DB.Query(ctx, `WITH items AS (SELECT d.kind,d.ref,d.title,d.at,
		CASE WHEN e.embedding IS NOT NULL THEN 'ready' WHEN e.error<>'' THEN 'failed' ELSE 'waiting' END AS state,
		COALESCE(e.error,'') AS error`+join+`)
		SELECT kind,ref,title,state,error FROM items WHERE $2='' OR state=$2
		ORDER BY at DESC NULLS LAST,kind,ref DESC LIMIT 41 OFFSET $3`, account, state, offset)
	if err != nil {
		return IndexOverview{}, err
	}
	documents, err := pgx.CollectRows(rows, pgx.RowToStructByPos[IndexedDocument])
	return IndexOverview{Counts: counts, Documents: documents}, err
}

type SearchHit struct {
	Ref          string    `json:"ref"`
	Kind         string    `json:"kind"`
	Title        string    `json:"title"`
	Details      string    `json:"details"`
	Status       string    `json:"status"`
	At           time.Time `json:"at"`
	Day          *string   `json:"day"`
	Semantic     bool      `json:"semantic"`
	CanEdit      bool      `json:"canEdit"`
	CollectionID *int64    `json:"collectionId"`
	score        float64
}

type QueryEmbedding struct {
	Vector     []float32
	Model      string
	Generation int64
}

func similarity(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot float64
	for i, value := range a {
		dot += float64(value) * float64(b[i])
	}
	return dot
}

func (s Planner) Search(ctx context.Context, account int64, query, scope, kind string, offset int, embedding QueryEmbedding) ([]SearchHit, error) {
	return s.SearchCollection(ctx, account, query, scope, kind, offset, embedding, -1)
}

func (s Planner) SearchCollection(ctx context.Context, account int64, query, scope, kind string, offset int, embedding QueryEmbedding, collection int64) ([]SearchHit, error) {
	rows, err := s.DB.Query(ctx, `WITH candidates AS (
		SELECT d.kind,d.ref,d.title,left(concat_ws(E'\n',nullif(d.details,''),nullif(d.source_text,'')),700) AS snippet,
			CASE WHEN d.archived THEN 'archived' WHEN d.completed THEN 'completed' ELSE 'open' END AS status,
			COALESCE(d.at,now()) AS at,to_char(d.day,'YYYY-MM-DD') AS day,
			CASE WHEN lower(d.title)=lower($2) THEN 3.0
			WHEN strpos(lower(d.title),lower($2))>0 THEN 1.4
			WHEN strpos(lower(d.details || ' ' || d.source_text),lower($2))>0 OR
				to_tsvector('simple', concat_ws(' ',d.title,d.details,d.source_text)) @@ plainto_tsquery('simple',$2) THEN 0.9
			ELSE 0.0 END::float8 AS score,e.embedding,COALESCE(access.can_edit,true) AS can_edit,d.collection_id
		FROM mission_search_documents d LEFT JOIN ai_settings a ON a.account_id=d.account_id
		LEFT JOIN search_embeddings e ON d.account_id=$1 AND `+currentEmbedding+` AND e.model=$5 AND e.generation=$6
		LEFT JOIN accessible_ideas access ON access.account_id=$1 AND access.idea_id=CASE WHEN d.kind='idea' THEN d.ref::bigint END
		WHERE (d.kind='idea' AND access.idea_id IS NOT NULL OR d.kind<>'idea' AND d.account_id=$1) AND ($4='' OR d.kind=$4)
		AND ($7::bigint=-1 OR (d.kind='idea' AND COALESCE(d.collection_id,0)=$7))
		AND ($3='all' OR $3='ideas' AND d.kind='idea' AND NOT d.archived OR $3='archive' AND (d.archived OR d.completed))
	) SELECT ref,kind,title,snippet,status,at,day,score,embedding,can_edit,collection_id FROM candidates WHERE score>0 OR embedding IS NOT NULL`,
		account, query, scope, kind, embedding.Model, embedding.Generation, collection)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	hits := make([]SearchHit, 0)
	for rows.Next() {
		var hit SearchHit
		var stored []float32
		if err := rows.Scan(&hit.Ref, &hit.Kind, &hit.Title, &hit.Details, &hit.Status, &hit.At, &hit.Day, &hit.score, &stored, &hit.CanEdit, &hit.CollectionID); err != nil {
			return nil, err
		}
		dot := similarity(embedding.Vector, stored)
		hit.Semantic = hit.score == 0
		if hit.Semantic && dot < .44 {
			continue
		}
		if dot > .44 {
			hit.score += .7 * dot
		}
		hit.Details = strings.TrimSpace(hit.Details)
		hits = append(hits, hit)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(hits, func(a, b SearchHit) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		default:
			if difference := b.At.Compare(a.At); difference != 0 {
				return difference
			}
			return strings.Compare(a.Kind+a.Ref, b.Kind+b.Ref)
		}
	})
	if offset >= len(hits) {
		return []SearchHit{}, nil
	}
	return hits[offset:min(len(hits), offset+41)], nil
}
