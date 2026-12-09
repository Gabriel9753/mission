package httpapp

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"mission/internal/auth"
	"mission/internal/store"
)

func goalTasksRead(p planRequest) {
	goal, err := strconv.ParseInt(p.r.URL.Query().Get("id"), 10, 64)
	if err != nil || goal < 1 {
		p.invalid("Wähle ein Ziel aus.")
		return
	}
	tasks, err := p.store.GoalTasks(p.r.Context(), p.account, goal)
	p.answer(map[string]any{"today": p.today.Format(dateFormat), "tasks": tasks}, err)
}

func teamRead(p planRequest) {
	goal, err := strconv.ParseInt(p.r.URL.Query().Get("id"), 10, 64)
	if err != nil || goal < 1 {
		p.invalid("Wähle ein gemeinsames Ziel aus.")
		return
	}
	day, ok := p.requestedDay(p.r.URL.Query().Get("day"))
	if !ok {
		return
	}
	week := monday(day)
	team, err := p.store.Team(p.r.Context(), p.account, goal, week, week.AddDate(0, 0, 7))
	p.answer(map[string]any{"week": week.Format(dateFormat), "team": team}, err)
}

func memberSave(p planRequest) {
	var input struct {
		GoalID   int64  `json:"goalId"`
		Username string `json:"username"`
		Remove   bool   `json:"remove"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	username, err := auth.Username(input.Username)
	if err != nil {
		p.invalid(err.Error())
		return
	}
	p.answer(nil, p.store.SetMember(p.r.Context(), p.account, input.GoalID, username, input.Remove))
}

func teamTaskSave(p planRequest) {
	var task store.TeamTask
	if !decode(p.w, p.r, &task) {
		return
	}
	task.Title = strings.TrimSpace(task.Title)
	if task.GoalID == nil || task.Title == "" || utf8.RuneCountInString(task.Title) > 240 || len(task.Notes) > 4096 || !validTaskColor(task.Color) {
		p.invalid("Prüfe das Ziel, den Titel und die Notizen.")
		return
	}
	if day, ok := p.optionalDay(task.Day); ok {
		p.answer(nil, p.store.SaveTeamTask(p.r.Context(), p.account, *task.GoalID, task, day))
	}
}

func targetSave(p planRequest) {
	var input struct {
		GoalID        int64 `json:"goalId"`
		TargetMinutes int   `json:"targetMinutes"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if input.TargetMinutes < 0 || input.TargetMinutes > 10080 {
		p.invalid("Prüfe das Wochenpensum des Ziels.")
		return
	}
	p.answer(nil, p.store.SetTarget(p.r.Context(), p.account, input.GoalID, monday(p.today), input.TargetMinutes))
}
