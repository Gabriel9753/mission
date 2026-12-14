package httpapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"

	"mission/internal/store"
)

const workspaceFileLimit = 64 << 20

func workspaceExport(p planRequest) {
	csv := p.r.URL.Query().Get("format") == "csv"
	data, err := p.store.ExportWorkspace(p.r.Context(), p.account, !csv)
	if err != nil || !csv {
		p.answer(data, err)
		return
	}
	var workspace store.WorkspaceData
	if err := json.Unmarshal(data, &workspace); err != nil {
		p.answer(nil, err)
		return
	}
	p.answer(map[string]string{"csv": workspaceCSV(workspace)}, nil)
}

func workspaceImport(p planRequest) {
	_ = http.NewResponseController(p.w).SetReadDeadline(time.Now().Add(60 * time.Second))
	_ = http.NewResponseController(p.w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	var input struct {
		Format string `json:"format"`
		Data   string `json:"data"`
	}
	const invalid = "Die Datei enthält ungültige Daten. Nutze einen Mission-Export oder eine CSV mit den Spalten title, day, goal, notes und completed."
	decoder := json.NewDecoder(http.MaxBytesReader(p.w, p.r.Body, 2*workspaceFileLimit))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil || len(input.Data) > workspaceFileLimit {
		p.invalid(invalid)
		return
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		p.invalid(invalid)
		return
	}
	var data store.WorkspaceData
	var err error
	raw := strings.TrimPrefix(input.Data, "\ufeff")
	switch input.Format {
	case "json":
		err = json.Unmarshal([]byte(raw), &data)
	case "csv":
		data, err = readWorkspaceCSV(raw, p.today)
	default:
		err = store.ErrInvalidData
	}
	if err != nil || !validWorkspace(data) {
		p.invalid(invalid)
		return
	}
	digest := sha256.Sum256([]byte(input.Format + "\x00" + raw))
	result, err := p.store.ImportWorkspace(p.r.Context(), p.account, data, digest[:])
	var dbErr *pgconn.PgError
	if errors.Is(err, store.ErrInvalidData) || errors.As(err, &dbErr) && (strings.HasPrefix(dbErr.Code, "22") || strings.HasPrefix(dbErr.Code, "23")) {
		p.invalid(invalid)
		return
	}
	p.answer(result, err)
}

func clearWorkspaceTasks(p planRequest) {
	var input struct {
		Confirmation string `json:"confirmation"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if input.Confirmation != "LÖSCHEN" {
		p.invalid("Bestätige mit LÖSCHEN.")
		return
	}
	count, err := p.store.ClearPersonalTasks(p.r.Context(), p.account)
	p.answer(map[string]int64{"count": count}, err)
}

func validWorkspace(data store.WorkspaceData) bool {
	if data.Version != 1 || len(data.Tasks)+len(data.Series)+len(data.Goals)+len(data.Entries)+len(data.Reviews)+len(data.Ideas)+len(data.Collections) > 20000 {
		return false
	}
	for _, collection := range data.Collections {
		if !validCollectionText(collection.Title, collection.Description) || collection.CreatedAt.IsZero() || collection.UpdatedAt.IsZero() {
			return false
		}
	}
	for _, goal := range data.Goals {
		if !validTitle(goal.Title, 120) || !validColor(goal.Color) {
			return false
		}
	}
	for _, task := range data.Tasks {
		if task.Activity && (task.Day != nil || task.CompletedAt != nil || task.SeriesID != nil) || !validTitle(task.Title, 240) || len(task.Notes) > 4096 || !validDate(task.Day) || !validDate(task.SeriesDay) || !validTaskColor(task.Color) || len(task.Checklist) > store.TaskChecklistLimit {
			return false
		}
		for _, step := range task.Checklist {
			if !validChecklistTitle(step.Title) {
				return false
			}
		}
	}
	for _, series := range data.Series {
		if !validTitle(series.Title, 240) || len(series.Notes) > 4096 || !validDate(&series.Start) || !validDate(series.End) ||
			series.Frequency == "weekly" && len(series.Weekdays) == 0 || len(series.Weekdays) > 7 || len(series.SkipDates) > 60 || !validTaskColor(series.Color) {
			return false
		}
		for _, day := range series.Weekdays {
			if day < 1 || day > 7 {
				return false
			}
		}
		for _, date := range series.SkipDates {
			if !validDate(&date) {
				return false
			}
		}
	}
	for _, idea := range data.Ideas {
		if idea.Title != "" && !validTitle(idea.Title, 240) || idea.Title == "" && strings.TrimSpace(idea.Body) == "" && len(idea.Attachments) == 0 || !validIdeaBody(idea.Body) || idea.CreatedAt.IsZero() ||
			len(idea.Summary) > 1400 || !validIdeaBody(idea.Summary) ||
			!idea.ExpiresAt.After(idea.CreatedAt) || !validateIdeaUploads(idea.Attachments) || len(idea.Notes) > store.IdeaNotesLimit {
			return false
		}
		for _, note := range idea.Notes {
			if !validIdeaNote(note.Body) || note.CreatedAt.IsZero() {
				return false
			}
		}
	}
	for _, review := range data.Reviews {
		if !validDate(&review.Week) || len(review.Wins) > 2048 || len(review.Obstacles) > 2048 || len(review.NextSteps) > 2048 {
			return false
		}
	}
	return true
}

func validTitle(title string, maxLength int) bool {
	return strings.TrimSpace(title) != "" && utf8.RuneCountInString(title) <= maxLength
}

func validDate(date *string) bool {
	if date == nil {
		return true
	}
	day, err := time.Parse(time.DateOnly, *date)
	return err == nil && day.Year() >= 1 && day.Year() <= 9998
}

func formulaPrefix(value string) bool {
	first := strings.TrimLeft(value, " \t\r\n")
	return first != "" && strings.ContainsRune("=+-@", rune(first[0]))
}

func csvText(value string) string {
	if strings.HasPrefix(value, "'") || formulaPrefix(value) {
		return "'" + value
	}
	return value
}

func csvReadText(value string) string {
	if rest, ok := strings.CutPrefix(value, "'"); ok && (strings.HasPrefix(rest, "'") || formulaPrefix(rest)) {
		return rest
	}
	return value
}

func workspaceCSV(data store.WorkspaceData) string {
	goals := make(map[int64]string, len(data.Goals))
	for _, goal := range data.Goals {
		goals[goal.ID] = goal.Title
	}
	var output bytes.Buffer
	writer := csv.NewWriter(&output)
	_ = writer.Write([]string{"title", "day", "goal", "notes", "completed", "color", "archived"})
	for _, task := range data.Tasks {
		if task.Activity || task.Deleted != nil {
			continue
		}
		var day, goal, color string
		if task.Day != nil {
			day = *task.Day
		}
		if task.GoalID != nil {
			goal = goals[*task.GoalID]
		}
		if task.Color != nil {
			color = *task.Color
		}
		_ = writer.Write([]string{csvText(task.Title), day, csvText(goal), csvText(task.Notes),
			strconv.FormatBool(task.CompletedAt != nil), color, strconv.FormatBool(task.ArchivedAt != nil)})
	}
	writer.Flush()
	return output.String()
}

func readWorkspaceCSV(raw string, today time.Time) (store.WorkspaceData, error) {
	data := store.WorkspaceData{Version: 1}
	reader := csv.NewReader(strings.NewReader(raw))
	header, err := reader.Read()
	if err != nil {
		return data, err
	}
	columns := make(map[string]int, len(header))
	for i, key := range header {
		columns[strings.TrimSpace(strings.ToLower(key))] = i
	}
	if _, ok := columns["title"]; !ok {
		return data, store.ErrInvalidData
	}
	goals := map[string]int64{}
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return data, nil
		}
		if err != nil || len(data.Tasks) >= 20000 {
			return data, store.ErrInvalidData
		}
		get := func(name string) string {
			if index, ok := columns[name]; ok {
				return csvReadText(record[index])
			}
			return ""
		}
		task := store.DataTask{Task: store.Task{ID: int64(len(data.Tasks) + 1), Title: get("title"), Notes: get("notes")}}
		if day := strings.TrimSpace(get("day")); day != "" {
			task.Day = &day
		}
		if color := strings.TrimSpace(get("color")); color != "" {
			task.Color = &color
		}
		switch strings.ToLower(strings.TrimSpace(get("archived"))) {
		case "true", "1", "ja":
			task.ArchivedAt = &today
		case "", "false", "0", "nein":
		default:
			return data, store.ErrInvalidData
		}
		if goal := strings.TrimSpace(get("goal")); goal != "" {
			id, found := goals[goal]
			if !found {
				id = int64(len(data.Goals) + 1)
				data.Goals = append(data.Goals, store.DataGoal{ID: id, Title: goal, Color: "green"})
				goals[goal] = id
			}
			task.GoalID = &id
		}
		switch strings.ToLower(strings.TrimSpace(get("completed"))) {
		case "true", "1", "ja":
			task.CompletedAt = &today
		case "", "false", "0", "nein":
		default:
			return data, store.ErrInvalidData
		}
		data.Tasks = append(data.Tasks, task)
	}
}
