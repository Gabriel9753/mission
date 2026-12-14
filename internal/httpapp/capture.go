package httpapp

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"mission/internal/store"
)

func quickCapture(p planRequest) {
	var input struct {
		Key          string `json:"key"`
		Owner        string `json:"owner"`
		Kind         string `json:"kind"`
		Title        string `json:"title"`
		Body         string `json:"body"`
		Source       string `json:"source"`
		CollectionID *int64 `json:"collectionId"`
	}
	// An encoded JSON string can take several bytes per character.
	if !decodeLimit(p.w, p.r, &input, 6*store.IdeaBodyLimit+(8<<10)) {
		return
	}
	if input.Owner != p.captureKey || p.captureKey == "" {
		writeError(p.w, http.StatusForbidden, "Melde dich mit dem Konto an, in dem du den Gedanken erfasst hast.")
		return
	}
	var requestKey pgtype.UUID
	if requestKey.Scan(input.Key) != nil || !requestKey.Valid || input.Kind != "idea" && input.Kind != "task" {
		p.invalid("Die Schnellerfassung enthält ungültige Daten.")
		return
	}
	body, source := strings.TrimSpace(input.Body), strings.TrimSpace(input.Source)
	title := strings.TrimSpace(input.Title)
	if title != "" && (input.Kind != "idea" || !validTitle(title, 240) || strings.ContainsRune(title, 0)) {
		p.invalid("Der Titel darf höchstens 240 Zeichen enthalten.")
		return
	}
	if input.Kind == "idea" && body != "" {
		body = input.Body
	}
	size := len(body) + len(source)
	if body != "" && source != "" {
		size += 2
	}
	if input.Kind == "idea" && size > store.IdeaBodyLimit {
		p.invalid("Der Text darf höchstens 128 KiB enthalten.")
		return
	}
	if size == 0 && title == "" || strings.ContainsRune(body, 0) {
		p.invalid("Die Erfassung braucht Text oder einen Link.")
		return
	}
	if input.Kind == "task" && size > 4000 {
		p.invalid("Die Erfassung braucht Text oder einen Link und darf höchstens 4.000 Bytes enthalten.")
		return
	}
	if source != "" && store.CaptureLink(source) == nil {
		p.invalid("Dieser Link kann nicht übernommen werden.")
		return
	}
	if input.CollectionID != nil && (input.Kind != "idea" || *input.CollectionID < 1) {
		p.invalid("Wähle eine gültige Collection.")
		return
	}
	entry, err := p.store.QuickCapture(p.r.Context(), p.account, requestKey, input.Kind, title, body, source, input.CollectionID)
	p.answer(entry, err)
}

// The installation can receive a share before its service worker takes control.
func serveShareTarget(assets fs.FS) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 3*store.IdeaBodyLimit+(8<<10))
		data := map[string]string{}
		if err := r.ParseForm(); err != nil {
			data["error"] = "Der geteilte Inhalt konnte nicht gelesen werden."
		} else {
			for _, key := range []string{"title", "text", "url"} {
				data[key] = r.PostForm.Get(key)
			}
		}
		shell, err := fs.ReadFile(assets, "index.html")
		if err != nil {
			failed(w, err)
			return
		}
		payload, _ := json.Marshal(data)
		slot := []byte(`<script type="application/json" id="mission-share">` + string(payload) + "</script>\n</body>")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(bytes.Replace(shell, []byte("</body>"), slot, 1))
	}
}
