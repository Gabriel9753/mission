package store

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Idea struct {
	Title          string     `json:"title"`
	ID             int64      `json:"id"`
	Body           string     `json:"body"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
	ExpiresAt      time.Time  `json:"expiresAt"`
	Pinned         bool       `json:"pinned"`
	Completed      bool       `json:"completed"`
	TaskID         *int64     `json:"taskId"`
	Link           *IdeaLink  `json:"link,omitempty" db:"-"`
	Links          []IdeaLink `json:"links"`
	Files          []IdeaFile `json:"files,omitempty"`
	Notes          []IdeaNote `json:"notes,omitempty"`
	Summary        string     `json:"summary,omitempty"`
	SummaryError   string     `json:"summaryError,omitempty"`
	SummaryPending bool       `json:"summaryPending,omitempty"`
	CollectionID   *int64     `json:"collectionId"`
	CanEdit        bool       `json:"canEdit"`
	CanManage      bool       `json:"canManage"`
	CanMove        bool       `json:"canMove"`
	CanSummarize   bool       `json:"canSummarize"`
}

const IdeaBodyLimit = 128 << 10

var ErrIdeaFiles = errors.New("invalid idea attachments")

const ideaFields = `SELECT i.title,i.id,i.body,i.created_at,i.updated_at,i.expires_at,i.pinned,i.completed,
	CASE WHEN i.account_id=$1 THEN i.task_id END,
	COALESCE((SELECT jsonb_agg(jsonb_build_object('id',l.id,'url',l.url,'title',l.title,'description',l.description,
		'processed',l.processed_at IS NOT NULL,'processingError',l.processing_error,'summary',l.summary,'summaryError',l.summary_error,
		'thumbnail',l.thumbnail IS NOT NULL,'thumbnailPending',NOT l.thumbnail_checked,
		'video',l.video_url<>'','videoReady',COALESCE(i.account_id=$1 AND a.summary_provider='google' AND k.api_key IS NOT NULL AND a.summary_model<>'',false),
		'summaryPending',COALESCE((k.api_key IS NOT NULL OR a.summary_provider='ollama') AND a.summary_model<>'' AND l.processed_at IS NOT NULL
			AND (l.source_text<>'' OR l.video_url<>'' AND a.summary_provider='google') AND
			(a.summary_model<>l.summary_model OR a.summary_provider<>l.summary_provider),false)) ORDER BY l.position,l.id)
		FROM idea_links l WHERE l.idea_id=i.id), '[]'::jsonb),
	COALESCE((SELECT jsonb_agg(jsonb_build_object('id',f.id,'name',f.name,'mime',f.mime,'size',f.size,'inlineKey',COALESCE(f.inline_key::text,''),
		'excerpt',left(f.source_text,350),'processed',f.processed_at IS NOT NULL,'processingError',f.processing_error,'summary',f.summary,'summaryError',f.summary_error,
		'summaryPending',COALESCE(f.mime='application/pdf' AND (k.api_key IS NOT NULL OR a.summary_provider='ollama') AND a.summary_model<>'' AND
			f.processed_at IS NOT NULL AND (f.source_text<>'' OR a.ocr AND a.summary_provider<>'ollama') AND
			(a.summary_model<>f.summary_model OR a.summary_provider<>f.summary_provider),false)) ORDER BY f.id)
		FROM idea_files f WHERE f.idea_id=i.id), '[]'::jsonb),
	COALESCE((SELECT jsonb_agg(jsonb_build_object('id',n.id,'body',n.body,'createdAt',n.created_at) ORDER BY n.id)
		FROM idea_notes n WHERE n.idea_id=i.id), '[]'::jsonb), i.summary,i.summary_error,i.summary_requested_at IS NOT NULL,i.collection_id,
	access.can_edit,access.can_manage,access.can_move,access.can_edit AND i.account_id=$1
	FROM ideas i JOIN accessible_ideas access ON access.idea_id=i.id
	LEFT JOIN ai_settings a ON a.account_id=i.account_id AND EXISTS (
		SELECT 1 FROM accessible_ideas author WHERE author.idea_id=i.id AND author.account_id=i.account_id AND author.can_edit
	)
	LEFT JOIN ai_credentials k ON k.account_id=a.account_id AND k.provider=a.summary_provider WHERE access.account_id=$1`

func (s Planner) Ideas(ctx context.Context, account, scope int64, archived bool) ([]Idea, error) {
	rows, err := s.DB.Query(ctx, ideaFields+` AND ($2::bigint = -1 OR COALESCE(i.collection_id,0) = $2)
		AND `+activeIdea+` <> $3 ORDER BY i.pinned DESC,i.updated_at DESC,i.created_at DESC,i.id DESC`, account, scope, archived)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanIdea)
}

func (s Planner) Idea(ctx context.Context, account, id int64) (Idea, error) {
	rows, err := s.DB.Query(ctx, ideaFields+" AND i.id=$2", account, id)
	if err != nil {
		return Idea{}, err
	}
	return pgx.CollectOneRow(rows, scanIdea)
}

func scanIdea(row pgx.CollectableRow) (Idea, error) {
	idea, err := pgx.RowToStructByPos[Idea](row)
	if len(idea.Links) > 0 {
		idea.Link = &idea.Links[0]
	}
	return idea, err
}

func (s Planner) SaveIdea(ctx context.Context, account, id int64, body string, files []IdeaUpload, remove []int64, key pgtype.UUID) (Idea, error) {
	return s.SaveIdeaInCollection(ctx, account, id, body, files, remove, key, nil, "")
}

func (s Planner) SaveIdeaInCollection(ctx context.Context, account, id int64, body string, files []IdeaUpload, remove []int64, key pgtype.UUID, collection *int64, title string) (Idea, error) {
	err := s.write(ctx, func(tx pgx.Tx) error {
		if key.Valid {
			err := tx.QueryRow(ctx, "SELECT entry_id FROM quick_capture_receipts WHERE account_id=$1 AND request_key=$2 AND kind='idea'",
				account, key).Scan(&id)
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if id == 0 {
			if err := insertIdea(ctx, tx, account, title, body, collection, &id); err != nil {
				return err
			}
		} else if err := tx.QueryRow(ctx, `UPDATE ideas SET body=$3,title=$5,
			updated_at=CASE WHEN body IS DISTINCT FROM $3 OR $4 OR title IS DISTINCT FROM $5 THEN now() ELSE updated_at END
			WHERE id=$2 AND EXISTS(SELECT 1 FROM accessible_ideas WHERE idea_id=$2 AND account_id=$1 AND can_edit)
			RETURNING id`, account, id, body, len(files)+len(remove) > 0, title).Scan(&id); err != nil {
			return err
		}
		if len(remove) != 0 {
			if _, err := tx.Exec(ctx, "DELETE FROM idea_files WHERE idea_id=$1 AND id=ANY($2)", id, remove); err != nil {
				return err
			}
		}
		var count, size int
		if err := tx.QueryRow(ctx, "SELECT count(*),COALESCE(sum(size),0) FROM idea_files WHERE idea_id=$1", id).Scan(&count, &size); err != nil {
			return err
		}
		count += len(files)
		for _, file := range files {
			size += len(file.Data)
		}
		if count > IdeaFilesPerEntry || size > IdeaTotalFileLimit || count == 0 && strings.TrimSpace(body) == "" && title == "" {
			return ErrIdeaFiles
		}
		if err := insertIdeaFiles(ctx, tx, id, files); err != nil {
			return err
		}
		if err := updateIdeaLinks(ctx, tx, id, body); err != nil {
			return err
		}
		if key.Valid {
			_, err := tx.Exec(ctx, "INSERT INTO quick_capture_receipts (account_id,request_key,kind,entry_id) VALUES ($1,$2,'idea',$3)", account, key, id)
			return err
		}
		return nil
	})
	if err != nil {
		return Idea{}, err
	}
	return s.Idea(ctx, account, id)
}

func (s Planner) RetryIdeaSources(ctx context.Context, account, id int64) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var allowed int64
		if err := tx.QueryRow(ctx, `SELECT i.id FROM ideas i JOIN accessible_ideas access ON access.idea_id=i.id
			WHERE i.id=$2 AND i.account_id=$1 AND access.account_id=$1 AND access.can_edit`, account, id).Scan(&allowed); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE idea_links SET processed_at=NULL,
			processing_error='',summary_model='',summary_error=''
			WHERE idea_id=$2 AND processed_at IS NOT NULL
			AND EXISTS(SELECT 1 FROM ideas WHERE id=$2 AND account_id=$1)`, account, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE idea_files SET processed_at=NULL,
			processing_error='',summary_model='',summary_error=''
			WHERE idea_id=$2 AND mime='application/pdf' AND processed_at IS NOT NULL
			AND EXISTS(SELECT 1 FROM ideas WHERE id=$2 AND account_id=$1)`, account, id)
		return err
	})
}

func (s Planner) DeleteIdea(ctx context.Context, account, id int64, remember bool) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var author int64
		err := tx.QueryRow(ctx, `DELETE FROM ideas WHERE id=$2 AND EXISTS (
			SELECT 1 FROM accessible_ideas WHERE idea_id=$2 AND account_id=$1 AND can_manage
		) RETURNING account_id`, account, id).Scan(&author)
		if err != nil {
			return err
		}
		if remember {
			if _, err := tx.Exec(ctx, "UPDATE accounts SET skip_idea_delete_confirm=true WHERE id=$1", account); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx, "DELETE FROM search_embeddings WHERE account_id=$1 AND kind='idea' AND ref=$2::bigint::text", author, id)
		return err
	})
}

func (s Planner) SetIdea(ctx context.Context, account, id int64, action string, state bool) error {
	var query string
	switch action {
	case "pin":
		query = "UPDATE ideas SET pinned = $3"
	case "check":
		query = "UPDATE ideas SET completed = $3"
	case "archive":
		query = `UPDATE ideas SET archived_at = CASE WHEN $3 THEN COALESCE(archived_at, now()) END,
			expires_at = CASE WHEN NOT $3 AND (archived_at IS NOT NULL OR expires_at <= now())
				THEN now() + interval '336 hours' ELSE expires_at END`
	default:
		return ErrConflict
	}
	return s.write(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, query+` WHERE id=$2 AND EXISTS (
			SELECT 1 FROM accessible_ideas WHERE idea_id=$2 AND account_id=$1 AND can_edit)`, account, id, state)
		if err == nil && result.RowsAffected() == 0 {
			return pgx.ErrNoRows
		}
		return err
	})
}

type ConvertedIdea struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
}

func ideaTaskText(body string) (title, notes string) {
	body = strings.TrimSpace(body)
	const maxWords, maxTitle = 6, 120
	var words, characters int
	inWord := false
	end := len(body)
	for offset, r := range body {
		separator := unicode.IsSpace(r)
		if r == '\n' || r == '\r' || characters == maxTitle || !separator && !inWord && words == maxWords {
			end = offset
			break
		}
		if !separator && !inWord {
			words++
		}
		inWord = !separator
		characters++
	}
	return strings.TrimSpace(body[:end]), strings.TrimSpace(body[end:])
}

func (s Planner) ConvertIdea(ctx context.Context, account, id int64, day *time.Time) (ConvertedIdea, error) {
	var task ConvertedIdea
	err := s.write(ctx, func(tx pgx.Tx) error {
		var title, body, fileName string
		var linked *int64
		if err := tx.QueryRow(ctx, `SELECT i.title,body, COALESCE((SELECT name FROM idea_files f WHERE f.idea_id=i.id ORDER BY f.id LIMIT 1),''), (SELECT id FROM tasks t WHERE t.id = i.task_id
			AND assignee_id = $1 AND deleted_at IS NULL) FROM ideas i
			JOIN accessible_ideas access ON access.idea_id=i.id AND access.account_id=$1
			WHERE i.id=$2 AND access.can_move FOR UPDATE OF i`,
			account, id).Scan(&title, &body, &fileName, &linked); err != nil {
			return err
		}
		if linked != nil {
			task.ID = *linked
			return tx.QueryRow(ctx, "SELECT title FROM tasks WHERE id = $1", task.ID).Scan(&task.Title)
		}
		text := strings.TrimSpace(inlineImage.ReplaceAllString(body, ""))
		fields := capturedTask(strings.TrimPrefix(text, "# "), "")
		if title != "" {
			fields.Title = title
			fields.Notes = ClipText(text, 4096)
		}
		if fields.Title == "" {
			fields.Title, _ = ideaTaskText(fileName)
			if title != "" {
				fields.Title = title
				fields.Notes = ClipText(text, 4096)
			}
			if fields.Title == "" {
				fields.Title = "Idee"
			}
		}
		var err error
		if task.ID, err = insertTask(ctx, tx, account, fields, day, false); err != nil {
			return err
		}
		task.Title = fields.Title
		_, err = tx.Exec(ctx, "UPDATE ideas SET task_id = $2, completed = true WHERE id = $1", id, task.ID)
		return err
	})
	return task, err
}
