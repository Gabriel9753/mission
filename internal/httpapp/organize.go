package httpapp

import (
	"bytes"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"mission/internal/store"
)

func validColor(color string) bool {
	switch color {
	case "green", "blue", "amber", "rose", "violet", "teal", "cyan", "lime", "orange", "pink", "red", "indigo", "slate":
		return true
	default:
		return false
	}
}

func validTaskColor(color *string) bool {
	return color == nil || validColor(*color)
}

func taskSuggestions(p planRequest) {
	data, err := p.store.TaskSuggestions(p.r.Context(), p.account)
	p.answer(data, err)
}

func taskNotes(p planRequest) {
	var input struct {
		ID    int64  `json:"id"`
		Notes string `json:"notes"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if len(input.Notes) > 4096 {
		p.invalid("Notizen dürfen höchstens 4.096 Bytes enthalten.")
		return
	}
	p.answer(nil, p.store.SaveTaskNotes(p.r.Context(), p.account, input.ID, input.Notes))
}

func taskArchive(p planRequest) {
	var input struct {
		ID       int64 `json:"id"`
		Archived bool  `json:"archived"`
	}
	if decode(p.w, p.r, &input) {
		p.answer(nil, p.store.ArchiveTask(p.r.Context(), p.account, input.ID, input.Archived))
	}
}

func goalDelete(p planRequest) {
	var input struct {
		ID int64 `json:"id"`
	}
	if decode(p.w, p.r, &input) {
		p.answer(nil, p.store.DeleteGoal(p.r.Context(), p.account, input.ID))
	}
}

func historyRead(p planRequest) {
	values := p.r.URL.Query()
	query, kind := strings.TrimSpace(values.Get("q")), values.Get("kind")
	offset, _ := strconv.Atoi(values.Get("offset"))
	if len(query) > 512 || offset < 0 || offset > 100000 || kind != "" && kind != "task" && kind != "goal" && kind != "idea" {
		p.invalid("Prüfe Suchbegriff und Filter.")
		return
	}
	data, err := p.store.History(p.r.Context(), p.account, query, kind, offset)
	p.answer(data, err)
}

func ideasRead(p planRequest) {
	scope, ok := ideaCollectionScope(p)
	if !ok {
		return
	}
	data, err := p.store.Ideas(p.r.Context(), p.account, scope, p.r.URL.Query().Get("archived") == "1")
	p.answer(data, err)
}

func ideaRead(p planRequest) {
	id, err := strconv.ParseInt(p.r.URL.Query().Get("id"), 10, 64)
	if err != nil || id < 1 {
		p.invalid("Wähle eine Idee aus.")
		return
	}
	idea, err := p.store.Idea(p.r.Context(), p.account, id)
	p.answer(idea, err)
}

func ideaFile(p planRequest) {
	id, err := strconv.ParseInt(p.r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		p.invalid("Wähle eine Datei aus.")
		return
	}
	file, err := p.store.IdeaDownload(p.r.Context(), p.account, id)
	if err != nil {
		p.answer(nil, err)
		return
	}
	disposition := "inline"
	if p.r.URL.Query().Has("download") {
		disposition = "attachment"
	}
	p.w.Header().Set("Content-Type", file.Mime)
	p.w.Header().Set("Cache-Control", "private, no-store")
	p.w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": file.Name}))
	http.ServeContent(p.w, p.r, file.Name, time.Time{}, bytes.NewReader(file.Data))
}

func validateIdeaUploads(files []store.IdeaUpload) bool {
	size := 0
	keys := make(map[pgtype.UUID]bool)
	if len(files) > store.IdeaFilesPerEntry {
		return false
	}
	for i := range files {
		file := &files[i]
		size += len(file.Data)
		if len(file.Data) == 0 || len(file.Data) > store.IdeaFileLimit || size > store.IdeaTotalFileLimit {
			return false
		}
		file.Mime = http.DetectContentType(file.Data)
		switch file.Mime {
		case "image/png", "image/jpeg", "image/gif", "image/webp", "application/pdf":
			file.Name = store.CleanIdeaFilename(file.Name)
		default:
			return false
		}
		if file.InlineKey != "" {
			var key pgtype.UUID
			if !strings.HasPrefix(file.Mime, "image/") || len(file.InlineKey) != 36 || key.Scan(file.InlineKey) != nil || !key.Valid || keys[key] {
				return false
			}
			file.InlineKey = strings.ToLower(file.InlineKey)
			keys[key] = true
		}
	}
	return true
}

func ideaSave(p planRequest) {
	_ = http.NewResponseController(p.w).SetReadDeadline(time.Now().Add(45 * time.Second))
	_ = http.NewResponseController(p.w).SetWriteDeadline(time.Now().Add(45 * time.Second))
	var input struct {
		ID           int64              `json:"id"`
		Title        string             `json:"title"`
		Body         string             `json:"body"`
		Files        []store.IdeaUpload `json:"files"`
		Remove       []int64            `json:"remove"`
		Key          string             `json:"key"`
		CollectionID *int64             `json:"collectionId"`
	}
	if !decodeLimit(p.w, p.r, &input, (4*store.IdeaTotalFileLimit/3)+(32<<10)+6*store.IdeaBodyLimit) {
		return
	}
	input.Title = strings.TrimSpace(input.Title)
	if utf8.RuneCountInString(input.Title) > 240 || strings.ContainsRune(input.Title, 0) {
		p.invalid("Der Titel darf höchstens 240 Zeichen enthalten.")
		return
	}
	if input.CollectionID != nil && (input.ID != 0 || *input.CollectionID < 1) {
		p.invalid("Wähle eine gültige Collection.")
		return
	}
	if input.ID < 0 || !validIdeaBody(input.Body) {
		p.invalid("Der Text darf höchstens 128 KiB enthalten.")
		return
	}
	if len(input.Remove) > store.IdeaFilesPerEntry || !validateIdeaUploads(input.Files) {
		p.invalid("Erlaubt sind bis zu sechs Bilder, GIFs oder PDFs mit je 8 MB und insgesamt 24 MB.")
		return
	}
	var key pgtype.UUID
	if input.Key != "" && key.Scan(input.Key) != nil {
		p.invalid("Die Schnellerfassung enthält ungültige Daten.")
		return
	}
	data, err := p.store.SaveIdeaInCollection(p.r.Context(), p.account, input.ID, input.Body, input.Files, input.Remove, key, input.CollectionID, input.Title)
	if errors.Is(err, store.ErrIdeaFiles) {
		p.invalid("Eine Idee braucht Text oder einen Anhang. Pro Idee sind bis zu sechs Dateien und 24 MB möglich.")
		return
	}
	p.answer(data, err)
}

func validIdeaBody(body string) bool {
	return len(body) <= store.IdeaBodyLimit && utf8.ValidString(body) && !strings.ContainsRune(body, 0)
}

func ideaRetry(p planRequest) {
	var input struct {
		ID int64 `json:"id"`
	}
	if decode(p.w, p.r, &input) {
		p.answer(nil, p.store.RetryIdeaSources(p.r.Context(), p.account, input.ID))
	}
}

func ideaSummary(p planRequest) {
	var input struct{ ID int64 }
	if !decode(p.w, p.r, &input) {
		return
	}
	settings, err := p.store.AISettings(p.r.Context(), p.account)
	if err != nil {
		p.answer(nil, err)
		return
	}
	if settings.SummaryModel == "" || settings.SummaryProvider != store.Ollama && settings.SummaryKey == "" ||
		settings.SummaryProvider == store.Ollama && !p.library.HasOllama() {
		p.invalid("Richte zuerst ein Modell für Zusammenfassungen unter KI und Suche ein.")
		return
	}
	p.answer(nil, p.store.QueueIdeaSummary(p.r.Context(), p.account, input.ID))
}

func ideaDelete(p planRequest) {
	var input struct {
		ID       int64 `json:"id"`
		Remember bool  `json:"remember"`
	}
	if decode(p.w, p.r, &input) {
		p.answer(nil, p.store.DeleteIdea(p.r.Context(), p.account, input.ID, input.Remember))
	}
}

func ideaNote(p planRequest) {
	var input struct {
		IdeaID int64 `json:"ideaId"`
		ID     int64
		Body   string
		Delete bool
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	body := strings.TrimSpace(input.Body)
	if input.IdeaID <= 0 || input.ID < 0 || input.Delete && input.ID == 0 ||
		!input.Delete && !validIdeaNote(body) {
		p.invalid("Gib eine Randnotiz mit höchstens 1.200 Bytes ein.")
		return
	}
	if input.Delete {
		body = ""
	}
	err := p.store.SetIdeaNote(p.r.Context(), p.account, input.IdeaID, input.ID, body)
	if errors.Is(err, store.ErrIdeaNotes) {
		p.invalid("Pro Idee sind bis zu 50 Randnotizen möglich.")
		return
	}
	p.answer(nil, err)
}

func validIdeaNote(body string) bool {
	return strings.TrimSpace(body) != "" && len(body) <= 1200 && utf8.ValidString(body) && !strings.ContainsRune(body, 0)
}

func ideaState(p planRequest) {
	var input struct {
		ID     int64  `json:"id"`
		Action string `json:"action"`
		State  bool   `json:"state"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	switch input.Action {
	case "pin", "check", "archive":
		p.answer(nil, p.store.SetIdea(p.r.Context(), p.account, input.ID, input.Action, input.State))
	default:
		p.invalid("Wähle eine gültige Aktion.")
	}
}

func ideaConvert(p planRequest) {
	var input struct {
		ID  int64   `json:"id"`
		Day *string `json:"day"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if day, ok := p.optionalDay(input.Day); ok {
		task, err := p.store.ConvertIdea(p.r.Context(), p.account, input.ID, day)
		p.answer(task, err)
	}
}

func manageFiles(p planRequest) {
	if p.r.Method == http.MethodGet {
		files, err := p.store.Files(p.r.Context(), p.account)
		p.answer(files, err)
		return
	}
	var input struct {
		ID     int64
		Name   string
		Delete bool
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if !input.Delete && (input.Name == "" || store.CleanIdeaFilename(input.Name) != input.Name) || input.Delete && input.Name != "" {
		p.invalid("Prüfe den Dateinamen.")
		return
	}
	err := p.store.ManageFile(p.r.Context(), p.account, input.ID, input.Name)
	if errors.Is(err, store.ErrConflict) || errors.Is(err, store.ErrIdeaFiles) || errors.Is(err, pgx.ErrNoRows) {
		p.invalid("Prüfe Dateiname, Endung und Zugriffsrechte.")
		return
	}
	p.answer(nil, err)
}
