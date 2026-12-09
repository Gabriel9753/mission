package httpapp

import (
	"strconv"
	"time"

	"mission/internal/store"
)

func ideaCalendar(p planRequest) {
	const monthLayout = "2006-01"
	params := p.r.URL.Query()
	scope, ok := ideaCollectionScope(p)
	if !ok {
		return
	}
	if raw := params.Get("day"); raw != "" {
		day, ok := p.requestedDay(raw)
		if !ok {
			return
		}
		offset := 0
		if value := params.Get("offset"); value != "" {
			var err error
			offset, err = strconv.Atoi(value)
			if err != nil || offset < 0 || offset > 100000 {
				p.invalid("Prüfe Suchbegriff und Filter.")
				return
			}
		}
		const pageSize = 25
		entries, err := p.store.IdeasCreatedOn(p.r.Context(), p.account, day, offset, pageSize+1, scope)
		more := len(entries) > pageSize
		if more {
			entries = entries[:pageSize]
		}
		p.answer(struct {
			Entries []store.IdeaCalendarEntry `json:"entries"`
			More    bool                      `json:"more"`
		}{entries, more}, err)
		return
	}
	raw := params.Get("month")
	if raw == "" {
		raw = p.today.Format(monthLayout)
	}
	month, err := time.ParseInLocation(monthLayout, raw, p.zone)
	if err != nil || month.Year() < 1 || month.Year() > 9998 || raw != month.Format(monthLayout) {
		p.invalid("Bitte gib ein gültiges Datum an.")
		return
	}
	days, err := p.store.IdeaActivity(p.r.Context(), p.account, month, scope)
	p.answer(days, err)
}
