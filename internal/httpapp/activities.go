package httpapp

import (
	"net/http"
	"strconv"
	"strings"
)

func validBookingNote(p planRequest, note string) bool {
	if len(note) > 65536 || strings.ContainsRune(note, 0) {
		p.invalid("Die Buchungsnotiz ist ungültig oder zu lang.")
		return false
	}
	return true
}

func assignGoal(p planRequest) {
	var input struct{ TaskID, GoalID int64 }
	if decode(p.w, p.r, &input) {
		p.answer(nil, p.store.AssignGoal(p.r.Context(), p.account, input.TaskID, input.GoalID))
	}
}

func activityHistory(p planRequest) {
	id, err := strconv.ParseInt(p.r.URL.Query().Get("id"), 10, 64)
	if err != nil || id < 1 {
		p.invalid("Wähle eine Aktivität.")
		return
	}
	entries, err := p.store.ActivityHistory(p.r.Context(), p.account, id)
	p.answer(entries, err)
}

func entryNote(p planRequest) {
	var input struct {
		ID   int64
		Note string
	}
	if !decodeLimit(p.w, p.r, &input, 400<<10) || !validBookingNote(p, input.Note) {
		return
	}
	err := p.store.SaveEntryNote(p.r.Context(), p.account, input.ID, input.Note)
	p.answer(nil, err)
}

func mergeSettings(p planRequest) {
	var input struct {
		Minutes int `json:"minutes"`
	}
	if p.r.Method == http.MethodPost {
		if !decode(p.w, p.r, &input) {
			return
		}
		if input.Minutes < 0 || input.Minutes > 1440 {
			p.invalid("Wähle 0 bis 1440 Minuten.")
			return
		}
		err := p.store.SaveMergeMinutes(p.r.Context(), p.account, input.Minutes)
		p.answer(nil, err)
		return
	}
	minutes, err := p.store.MergeMinutes(p.r.Context(), p.account)
	input.Minutes = minutes
	p.answer(input, err)
}

func removeEntry(p planRequest) {
	var input struct {
		ID   int64
		Undo bool
	}
	if decode(p.w, p.r, &input) {
		p.answer(nil, p.store.RemoveEntry(p.r.Context(), p.account, input.ID, input.Undo))
	}
}
