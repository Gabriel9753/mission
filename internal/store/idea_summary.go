package store

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type IdeaSummaryJob struct {
	ID, Account, ScanID              int64
	Requested, Updated               time.Time
	Body, LinkedText, VideoURL, PDFs string
}

func (s Planner) QueueIdeaSummary(ctx context.Context, account, id int64) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, `UPDATE ideas SET summary_requested_at=COALESCE(summary_requested_at, now()), summary_error=''
			WHERE account_id=$1 AND id=$2 AND EXISTS (
				SELECT 1 FROM accessible_ideas WHERE idea_id=$2 AND account_id=$1 AND can_edit
			)`, account, id)
		if err == nil && result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
}

func (s Planner) NextIdeaSummary(ctx context.Context) (IdeaSummaryJob, error) {
	var job IdeaSummaryJob
	err := s.DB.QueryRow(ctx, `
		SELECT i.id,i.account_id,i.summary_requested_at,i.updated_at,i.body,
			COALESCE(l.material,''),COALESCE(l.video_url,''),
			COALESCE(f.material,''),COALESCE(f.scan_id,0)
		FROM ideas i JOIN accounts a ON a.id=i.account_id
		JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=i.account_id AND access.can_edit
		JOIN LATERAL (
			SELECT string_agg(COALESCE(NULLIF(source_text,''),NULLIF(summary,'')), E'\n\n' ORDER BY position,id) AS material,
				(array_agg(video_url ORDER BY position,id) FILTER (WHERE video_url<>'' AND source_text='' AND summary=''))[1] AS video_url,
				bool_or(processed_at IS NULL) AS pending
			FROM idea_links WHERE idea_id=i.id
		) l ON true
		JOIN LATERAL (
			SELECT string_agg(COALESCE(NULLIF(source_text,''),NULLIF(summary,'')), E'\n\n' ORDER BY id) AS material,
				min(id) FILTER (WHERE source_text='' AND summary='') AS scan_id,
				bool_or(processed_at IS NULL) AS pending
			FROM idea_files WHERE idea_id=i.id AND mime='application/pdf'
		) f ON true
		WHERE i.summary_requested_at IS NOT NULL AND a.disabled_at IS NULL
			AND NOT COALESCE(l.pending,false) AND NOT COALESCE(f.pending,false)
		ORDER BY i.summary_requested_at,i.id LIMIT 1`).Scan(&job.ID, &job.Account, &job.Requested,
		&job.Updated, &job.Body, &job.LinkedText, &job.VideoURL, &job.PDFs, &job.ScanID)
	return job, err
}

func (j IdeaSummaryJob) Material() string {
	body := strings.TrimSpace(inlineImage.ReplaceAllString(j.Body, ""))
	link := CaptureLink(body)
	if link != nil {
		body = ""
	} else if split := strings.LastIndex(body, "\n\n"); split >= 0 && CaptureLink(strings.TrimSpace(body[split+2:])) != nil {
		body = strings.TrimSpace(body[:split])
	}
	return strings.TrimSpace(strings.Join([]string{body, j.LinkedText, j.PDFs}, "\n\n"))
}

func (s Planner) IdeaSummaryImages(ctx context.Context, job IdeaSummaryJob) ([][]byte, error) {
	rows, err := s.DB.Query(ctx, `SELECT f.data FROM idea_files f JOIN ideas i ON i.id=f.idea_id
		JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=$2 AND access.can_edit
		WHERE i.id=$1 AND i.account_id=$2 AND f.mime LIKE 'image/%' ORDER BY f.id`, job.ID, job.Account)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[[]byte])
}

func (s Planner) FinishIdeaSummary(ctx context.Context, job IdeaSummaryJob, summary, problem string) error {
	_, err := s.DB.Exec(ctx, `UPDATE ideas SET summary_requested_at=NULL, summary_error=$4,
		summary=CASE WHEN $4='' THEN $3 ELSE summary END,
		updated_at=CASE WHEN $4='' THEN now() ELSE updated_at END
		WHERE id=$1 AND account_id=$2 AND summary_requested_at=$5 AND updated_at=$6
		AND EXISTS (SELECT 1 FROM accessible_ideas WHERE idea_id=$1 AND account_id=$2 AND can_edit)`,
		job.ID, job.Account, summary, problem, job.Requested, job.Updated)
	return err
}
