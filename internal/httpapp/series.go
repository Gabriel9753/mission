package httpapp

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"mission/internal/store"
)

func seriesRead(p planRequest) {
	id, err := strconv.ParseInt(p.r.URL.Query().Get("id"), 10, 64)
	if err != nil || id < 1 {
		p.invalid("Wähle eine Serie aus.")
		return
	}
	rule, err := p.store.Rule(p.r.Context(), p.account, id)
	p.answer(rule, err)
}

func seriesSave(p planRequest) {
	var input struct {
		Task store.Task `json:"task"`
		Rule store.Rule `json:"rule"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	task, rule := input.Task, input.Rule
	task.Title = strings.TrimSpace(task.Title)
	if task.Title == "" || utf8.RuneCountInString(task.Title) > 240 || len(task.Notes) > 4096 || task.Day == nil || !validTaskColor(task.Color) {
		p.invalid("Eine Serie braucht einen Titel und ein Startdatum. Notizen dürfen höchstens 4.096 Bytes enthalten.")
		return
	}
	start, ok := p.optionalDay(task.Day)
	if !ok {
		return
	}
	end, ok := p.optionalDay(rule.End)
	if !ok {
		return
	}
	if rule.Weekdays == nil {
		rule.Weekdays = []int16{}
	}
	for _, day := range rule.Weekdays {
		if day < 1 || day > 7 {
			p.invalid("Wähle gültige Wochentage.")
			return
		}
	}
	switch rule.Frequency {
	case "daily", "weekly", "monthly", "none":
	default:
		p.invalid("Wähle einen gültigen Wiederholungsrhythmus.")
		return
	}
	if (rule.Frequency == "weekly" && len(rule.Weekdays) == 0) || len(rule.Weekdays) > 7 ||
		rule.Every < 1 || rule.Every > 365 || (end != nil && end.Before(*start)) {
		p.invalid("Prüfe Intervall, Wochentage und Enddatum der Serie.")
		return
	}
	if len(rule.SkipDates) > 60 {
		p.invalid("Pro Serie sind bis zu 60 Ausnahmen möglich.")
		return
	}
	dates := make([]string, 0, len(rule.SkipDates))
	for _, date := range rule.SkipDates {
		if !validDate(&date) || date == *task.Day {
			p.invalid("Ausnahmen brauchen ein gültiges Datum nach dem ersten Termin.")
			return
		}
		if date > *task.Day {
			dates = append(dates, date)
		}
	}
	rule.SkipDates = dates
	p.answer(nil, p.store.SaveSeries(p.r.Context(), p.account, task, rule, start, end))
}
