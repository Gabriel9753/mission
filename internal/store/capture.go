package store

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type CapturedEntry struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
}

func CaptureLink(value string) *url.URL {
	link, err := url.Parse(value)
	if err != nil || (link.Scheme != "https" && link.Scheme != "http") ||
		link.Hostname() == "" || link.User != nil || strings.ContainsAny(value, " <>\t\r\n") {
		return nil
	}
	return link
}

func captureText(body, source string) string {
	if body == "" || source == "" {
		return body + source
	}
	return body + "\n\n" + source
}

func capturedTask(body, source string) Task {
	// Ideas store the shared link on a separate line, so export and archive search work as usual.
	if source == "" {
		body = strings.TrimSpace(body)
		if boundary := strings.LastIndex(body, "\n\n"); boundary >= 0 && CaptureLink(body[boundary+2:]) != nil {
			body, source = body[:boundary], body[boundary+2:]
		} else if CaptureLink(body) != nil {
			body, source = "", body
		}
	}
	const maxNotes = 4096
	title, notes := ideaTaskText(body)
	if link := CaptureLink(source); link != nil {
		if title == "" {
			title, _ = ideaTaskText(link.Hostname())
		}
		reference := "<" + source + ">"
		if len(reference) <= maxNotes {
			notes = captureText(strings.TrimSpace(ClipText(notes, max(0, maxNotes-len(reference)-2))), reference)
		}
	}
	return Task{Title: title, Notes: ClipText(notes, maxNotes)}
}

func (s Planner) QuickCapture(ctx context.Context, account int64, requestKey pgtype.UUID, kind, title, body, source string, collection *int64) (CapturedEntry, error) {
	var entry CapturedEntry
	err := s.write(ctx, func(tx pgx.Tx) error {
		var err error
		entry, err = captureEntry(ctx, tx, account, requestKey, kind, title, body, source, collection)
		return err
	})
	return entry, err
}

func captureEntry(ctx context.Context, tx pgx.Tx, account int64, requestKey pgtype.UUID, kind, title, body, source string, collection *int64) (CapturedEntry, error) {
	entry := CapturedEntry{Kind: kind}
	err := tx.QueryRow(ctx, "SELECT entry_id, kind FROM quick_capture_receipts WHERE account_id = $1 AND request_key = $2",
		account, requestKey).Scan(&entry.ID, &entry.Kind)
	if err == nil {
		if entry.Kind != kind {
			return CapturedEntry{}, ErrConflict
		}
		return entry, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return CapturedEntry{}, err
	}
	entry.Kind = kind
	if kind == "idea" {
		text := captureText(body, source)
		err = insertIdea(ctx, tx, account, title, text, collection, &entry.ID)
		if err == nil {
			err = updateIdeaLinks(ctx, tx, entry.ID, text)
		}
	} else {
		entry.ID, err = insertTask(ctx, tx, account, capturedTask(body, source), nil, false)
	}
	if err != nil {
		return CapturedEntry{}, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO quick_capture_receipts (account_id, request_key, kind, entry_id) VALUES ($1, $2, $3, $4)",
		account, requestKey, kind, entry.ID)
	return entry, err
}
