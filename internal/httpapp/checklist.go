package httpapp

import (
	"errors"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"mission/internal/store"
)

func checklistRead(p planRequest) {
	task, err := strconv.ParseInt(p.r.URL.Query().Get("taskId"), 10, 64)
	if err != nil || task <= 0 {
		p.invalid("Wähle eine gültige Aufgabe.")
		return
	}
	steps, err := p.store.TaskChecklist(p.r.Context(), p.account, task)
	p.answer(steps, err)
}

func checklistWrite(p planRequest) {
	var input struct {
		TaskID int64  `json:"taskId"`
		StepID int64  `json:"stepId"`
		Action string `json:"action"`
		Title  string `json:"title"`
		Done   *bool  `json:"done"`
		Key    string `json:"key"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if input.TaskID <= 0 {
		p.invalid("Wähle eine gültige Aufgabe.")
		return
	}
	var key pgtype.UUID
	title := strings.TrimSpace(input.Title)
	change := store.ChecklistChange{Action: input.Action, StepID: input.StepID, Title: title}
	switch input.Action {
	case "add":
		if !validChecklistTitle(title) || key.Scan(input.Key) != nil || !key.Valid {
			p.invalid("Gib einen Schritt mit höchstens 240 Zeichen ein.")
			return
		}
		change.Key = key
	case "done", "remove":
		if input.StepID <= 0 || (input.Action == "done" && input.Done == nil) {
			p.invalid("Wähle einen gültigen Schritt.")
			return
		}
		change.Done = input.Done != nil && *input.Done
	default:
		p.invalid("Diese Checklisten-Aktion ist unbekannt.")
		return
	}
	steps, err := p.store.ChangeTaskChecklist(p.r.Context(), p.account, input.TaskID, change)
	if errors.Is(err, store.ErrChecklistLimit) {
		p.invalid("Die Checkliste ist voll.")
		return
	}
	p.answer(steps, err)
}

func validChecklistTitle(title string) bool {
	return validTitle(title, 240) && !strings.ContainsAny(title, "\r\n\x00")
}
