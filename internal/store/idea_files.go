package store

import (
	"context"
	"errors"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const IdeaFileLimit = 8 << 20
const IdeaFilesPerEntry = 6
const IdeaTotalFileLimit = 24 << 20

type IdeaUpload struct {
	Name      string `json:"name"`
	Mime      string `json:"mime"`
	Data      []byte `json:"data"`
	InlineKey string `json:"inlineKey,omitempty"`
}

type IdeaSource struct {
	Processed       bool   `json:"processed"`
	ProcessingError string `json:"processingError"`
	Summary         string `json:"summary"`
	SummaryError    string `json:"summaryError"`
	SummaryPending  bool   `json:"summaryPending"`
}

type IdeaLink struct {
	ID               int64  `json:"id"`
	URL              string `json:"url"`
	Title            string `json:"title"`
	Description      string `json:"description"`
	Video            bool   `json:"video"`
	VideoReady       bool   `json:"videoReady"`
	Thumbnail        bool   `json:"thumbnail"`
	ThumbnailPending bool   `json:"thumbnailPending"`
	IdeaSource
}

type IdeaFile struct {
	Excerpt   string `json:"excerpt,omitempty"`
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Mime      string `json:"mime"`
	Size      int    `json:"size"`
	InlineKey string `json:"inlineKey,omitempty"`
	IdeaSource
}

var inlineImage = regexp.MustCompile(`(?i)!\[[^\]\n]*\]\(mission-image:[0-9a-f-]{36}\)|\[\[(?:\\[\\\[\]]|[^\\\[\]\r\n])+\.(?:png|jpe?g|gif|webp)\]\]`)

func CleanIdeaFilename(name string) string {
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	if name == "" || name == "." || name == ".." || name == "/" {
		return "Datei"
	}
	return ClipText(name, 180)
}

func ClipText(text string, length int) string {
	if len(text) <= length {
		return text
	}
	for length > 0 && !utf8.RuneStart(text[length]) {
		length--
	}
	return text[:length]
}

func insertIdeaFiles(ctx context.Context, tx pgx.Tx, id int64, files []IdeaUpload) error {
	for _, file := range files {
		if _, err := tx.Exec(ctx, `INSERT INTO idea_files (idea_id,name,mime,data,inline_key)
			VALUES ($1,$2,$3,$4,CASE WHEN $3 LIKE 'image/%' THEN COALESCE(NULLIF($5,'')::uuid,gen_random_uuid()) END)`,
			id, file.Name, file.Mime, file.Data, file.InlineKey); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.ConstraintName == "idea_files_inline_key" {
				return ErrIdeaFiles
			}
			return err
		}
	}
	return nil
}

func (s Planner) IdeaDownload(ctx context.Context, account, fileID int64) (IdeaUpload, error) {
	var file IdeaUpload
	err := s.DB.QueryRow(ctx, `SELECT f.name,f.mime,f.data FROM idea_files f JOIN accessible_ideas access ON access.idea_id=f.idea_id
		WHERE f.id=$2 AND access.account_id=$1`, account, fileID).Scan(&file.Name, &file.Mime, &file.Data)
	return file, err
}

type ManagedFile struct {
	ID         int64   `json:"id"`
	IdeaID     int64   `json:"ideaId"`
	Title      string  `json:"title"`
	Name       string  `json:"name"`
	Mime       string  `json:"mime"`
	Size       int     `json:"size"`
	Archived   bool    `json:"archived"`
	CanEdit    bool    `json:"canEdit"`
	Collection *string `json:"collection"`
}

func (s Planner) Files(ctx context.Context, account int64) ([]ManagedFile, error) {
	rows, err := s.DB.Query(ctx, `SELECT f.id,i.id,coalesce(nullif(i.title,''),nullif(left(split_part(i.body,chr(10),1),100),''),'Idee'),
		f.name,f.mime,f.size,NOT `+activeIdea+`,a.can_edit,c.title
		FROM idea_files f JOIN ideas i ON i.id=f.idea_id JOIN accessible_ideas a ON a.idea_id=i.id
		LEFT JOIN idea_collections c ON c.id=i.collection_id WHERE a.account_id=$1 ORDER BY f.id DESC`, account)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[ManagedFile])
}

func (s Planner) ManageFile(ctx context.Context, account, id int64, name string) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		var idea int64
		var old, key, body string
		var duplicate bool
		if err := tx.QueryRow(ctx, `SELECT i.id,f.name,COALESCE(f.inline_key::text,''),i.body,
			EXISTS(SELECT 1 FROM idea_files other WHERE other.idea_id=i.id AND other.id<>f.id AND lower(other.name)=lower(f.name))
			FROM idea_files f JOIN ideas i ON i.id=f.idea_id JOIN accessible_ideas a ON a.idea_id=i.id
			WHERE a.account_id=$1 AND a.can_edit AND f.id=$2 FOR UPDATE OF i,f`, account, id).Scan(&idea, &old, &key, &body, &duplicate); err != nil {
			return err
		}
		replacement := ""
		if name == "" {
			if _, err := tx.Exec(ctx, "DELETE FROM idea_files WHERE id=$1", id); err != nil {
				return err
			}
			if key != "" {
				body = strings.ReplaceAll(body, "![](mission-image:"+key+")", "")
			}
		} else {
			if !strings.EqualFold(path.Ext(name), path.Ext(old)) || strings.ContainsAny(name, "[]") {
				return ErrConflict
			}
			if err := tx.QueryRow(ctx, `UPDATE idea_files f SET name=$2 WHERE id=$1 AND NOT EXISTS (
				SELECT 1 FROM idea_files other WHERE other.idea_id=f.idea_id AND other.id<>f.id AND lower(other.name)=lower($2))
				RETURNING id`, id, name).Scan(&id); err != nil {
				return err
			}
			replacement = "[[" + name + "]]"
		}
		if key != "" && !duplicate {
			body = strings.ReplaceAll(body, "[["+old+"]]", replacement)
		}
		if len(body) > IdeaBodyLimit {
			return ErrIdeaFiles
		}
		_, err := tx.Exec(ctx, `UPDATE ideas SET updated_at=now(),body=$2,
			title=CASE WHEN title='' AND btrim($2,E' \n\t\r')='' AND NOT EXISTS(SELECT 1 FROM idea_files WHERE idea_id=$1)
			THEN $3 ELSE title END WHERE id=$1`, idea, body, old)
		return err
	})
}
