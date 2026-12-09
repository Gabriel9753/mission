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
