package httpapp

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"mission/internal/library"
	"mission/internal/store"
)

const dateFormat = "2006-01-02"

type planRequest struct {
	w          http.ResponseWriter
	r          *http.Request
	store      store.Planner
	library    *library.Service
	account    int64
	captureKey string
	zone       *time.Location
	today      time.Time
}

func (a *App) registerPlanner(mux *http.ServeMux) {
	for pattern, handler := range map[string]func(planRequest){
		"POST /api/v1/tasks/assign":      assignGoal,
		"GET /api/v1/activities/history": activityHistory,
		"GET /api/v1/log/settings":       mergeSettings, "POST /api/v1/log/settings": mergeSettings,
		"POST /api/v1/log/remove": removeEntry, "POST /api/v1/log/note": entryNote,
		"GET /api/v1/plan": planRead, "GET /api/v1/plan/activity": planActivity, "GET /api/v1/tasks": taskList,
		"GET /api/v1/inbox": inboxRead, "GET /api/v1/tasks/options": taskOptions,
		"POST /api/v1/tasks": taskSave, "POST /api/v1/tasks/move": taskMove, "POST /api/v1/tasks/complete": taskComplete,
		"POST /api/v1/tasks/delete":     taskDelete,
		"GET /api/v1/tasks/suggestions": taskSuggestions, "POST /api/v1/tasks/archive": taskArchive,
		"POST /api/v1/tasks/notes": taskNotes,
		"GET /api/v1/goals":        goalsRead, "POST /api/v1/goals": goalSave, "GET /api/v1/goals/tasks": goalTasksRead,
		"POST /api/v1/goals/delete": goalDelete, "GET /api/v1/history": historyRead,
		"GET /api/v1/ideas/files": manageFiles, "POST /api/v1/ideas/files": manageFiles,
		"GET /api/v1/ideas": ideasRead, "POST /api/v1/ideas": ideaSave,
		"GET /api/v1/ideas/collections": ideaCollectionsRead, "POST /api/v1/ideas/collections": ideaCollectionsWrite,
		"POST /api/v1/ideas/collection":         ideaMove,
		"GET /api/v1/ideas/collections/members": ideaCollectionMembersRead, "POST /api/v1/ideas/collections/members": ideaCollectionMemberSave,
		"GET /api/v1/ideas/calendar": ideaCalendar,
		"GET /api/v1/ideas/item":     ideaRead, "GET /api/v1/ideas/files/{id}": ideaFile, "POST /api/v1/ideas/retry": ideaRetry,
		"GET /api/v1/ideas/thumbnail/{id}":       ideaThumbnail,
		"GET /api/v1/ideas/link-thumbnails/{id}": ideaLinkThumbnail,
		"POST /api/v1/ideas/state":               ideaState, "POST /api/v1/ideas/convert": ideaConvert,
		"POST /api/v1/ideas/delete": ideaDelete, "POST /api/v1/ideas/note": ideaNote,
		"POST /api/v1/ideas/summary": ideaSummary,
		"GET /api/v1/search":         searchRead,
		"GET /api/v1/account/ai":     aiRead, "POST /api/v1/account/ai": aiSave,
		"GET /api/v1/account/ai/models": aiModels, "GET /api/v1/account/ai/index": aiIndex,
		"POST /api/v1/account/ai/models":  aiModels,
		"POST /api/v1/account/ai/reindex": aiReindex,
		"POST /api/v1/capture":            quickCapture,
		"GET /api/v1/team":                teamRead, "POST /api/v1/team/members": memberSave,
		"POST /api/v1/team/tasks": teamTaskSave, "POST /api/v1/goals/target": targetSave,
		"GET /api/v1/series": seriesRead, "POST /api/v1/series": seriesSave,
		"GET /api/v1/focus": focusRead, "POST /api/v1/focus/start": focusStart, "POST /api/v1/focus/pause": focusPause,
		"POST /api/v1/focus/pomodoro": focusPomodoro,
		"GET /api/v1/focus/checklist": checklistRead, "POST /api/v1/focus/checklist": checklistWrite,
		"GET /api/v1/focus/status": focusStatus,
		"POST /api/v1/focus/leave": focusLeave,
		"GET /api/v1/log":          logRead, "POST /api/v1/log": logSave,
		"GET /api/v1/review": reviewRead, "POST /api/v1/review": reviewSave,
		"GET /api/v1/account/data": workspaceExport, "POST /api/v1/account/import": workspaceImport,
		"POST /api/v1/account/tasks/clear": clearWorkspaceTasks,
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet {
				ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
				defer cancel()
				r = r.WithContext(ctx)
			}
			account, ok := a.requireAccount(w, r)
			if !ok {
				return
			}
			zone, err := time.LoadLocation(account.Timezone)
			if err != nil {
				failed(w, err)
				return
			}
			now := time.Now().In(zone)
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone)
			handler(planRequest{w: w, r: r, store: store.Planner{DB: a.accounts.DB}, library: a.library, account: account.ID, captureKey: account.CaptureKey, zone: zone, today: today})
		})
	}
}

func (p planRequest) answer(data any, err error) {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		writeError(p.w, http.StatusNotFound, "Dieser Eintrag wurde nicht gefunden.")
	case errors.Is(err, store.ErrUnavailableGoal):
		writeError(p.w, http.StatusBadRequest, "Dieses Ziel kann der Aufgabe nicht zugeordnet werden.")
	case errors.Is(err, store.ErrMerge):
		writeJSON(p.w, http.StatusOK, map[string]bool{"needsMerge": true})
	case errors.Is(err, store.ErrOverlap):
		writeError(p.w, http.StatusConflict, "Diese Zeit überschneidet sich mit einer Buchung oder einem laufenden Timer.")
	case errors.Is(err, store.ErrConflict):
		writeError(p.w, http.StatusConflict, "Der aktuelle Stand hat sich geändert. Lade die Ansicht neu.")
	case err != nil:
		failed(p.w, err)
	case data == nil:
		p.w.WriteHeader(http.StatusNoContent)
	default:
		writeJSON(p.w, http.StatusOK, data)
	}
}

func (p planRequest) invalid(message string) {
	writeError(p.w, http.StatusBadRequest, message)
}

func monday(day time.Time) time.Time {
	return day.AddDate(0, 0, -(int(day.Weekday())+6)%7)
}

func (p planRequest) requestedDay(raw string) (time.Time, bool) {
	if raw == "" {
		return p.today, true
	}
	date, err := time.ParseInLocation(dateFormat, raw, p.zone)
	if err != nil || date.Year() < 1 || date.Year() > 9998 {
		p.invalid("Bitte gib ein gültiges Datum an.")
		return time.Time{}, false
	}
	return date, true
}

func (p planRequest) optionalDay(raw *string) (*time.Time, bool) {
	if raw == nil {
		return nil, true
	}
	if *raw == "" {
		p.invalid("Bitte gib ein gültiges Datum an.")
		return nil, false
	}
	date, ok := p.requestedDay(*raw)
	return &date, ok
}

func planRead(p planRequest) {
	day, ok := p.requestedDay(p.r.URL.Query().Get("day"))
	if !ok {
		return
	}
	start := monday(day)
	end := start.AddDate(0, 0, 7)
	if err := p.store.Materialize(p.r.Context(), p.account, start, end); err != nil {
		p.answer(nil, err)
		return
	}
	tasks, err := p.store.Tasks(p.r.Context(), p.account, &start, &end, false)
	if err == nil && day.Equal(p.today) && p.r.URL.Query().Get("carry") == "1" {
		var carry []store.Task
		carry, err = p.store.CarryTasks(p.r.Context(), p.account, p.today)
		existing := make(map[int64]bool, len(tasks))
		for _, task := range tasks {
			existing[task.ID] = true
		}
		for _, task := range carry {
			if !existing[task.ID] {
				tasks = append(tasks, task)
			}
		}
	}
	p.answer(map[string]any{"today": p.today.Format(dateFormat), "day": day.Format(dateFormat),
		"week": start.Format(dateFormat), "tasks": tasks}, err)
}

func planActivity(p planRequest) {
	day, ok := p.requestedDay(p.r.URL.Query().Get("day"))
	if !ok {
		return
	}
	week := monday(day)
	events, err := p.store.PlanningActivity(p.r.Context(), p.account, week)
	p.answer(map[string]any{"week": week.Format(dateFormat), "events": events}, err)
}

func taskList(p planRequest) {
	tasks, err := p.store.Tasks(p.r.Context(), p.account, nil, nil, p.r.URL.Query().Get("scope") == "all")
	p.answer(tasks, err)
}

func inboxRead(p planRequest) {
	end := p.today.AddDate(0, 0, 7)
	if err := p.store.Materialize(p.r.Context(), p.account, p.today, end); err != nil {
		p.answer(nil, err)
		return
	}
	tasks, err := p.store.Tasks(p.r.Context(), p.account, nil, nil, false)
	if err != nil {
		p.answer(nil, err)
		return
	}
	upcoming, err := p.store.Tasks(p.r.Context(), p.account, &p.today, &end, false)
	p.answer(map[string]any{"today": p.today.Format(dateFormat), "tasks": tasks, "upcoming": upcoming}, err)
}

func taskOptions(p planRequest) {
	tasks, err := p.store.TaskOptions(p.r.Context(), p.account, p.today)
	p.answer(tasks, err)
}

func taskSave(p planRequest) {
	var input struct {
		store.Task
		Placement string `json:"placement"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	task := input.Task
	task.Title = strings.TrimSpace(task.Title)
	if task.Title == "" || utf8.RuneCountInString(task.Title) > 240 || len(task.Notes) > 4096 || task.ID < 0 {
		p.invalid("Eine Aufgabe braucht einen Titel mit höchstens 240 Zeichen und Notizen mit höchstens 4.096 Bytes.")
		return
	}
	if task.Activity && task.Day != nil || !validTaskColor(task.Color) || input.Placement != "" && input.Placement != "top" && input.Placement != "bottom" {
		p.invalid("Prüfe Farbe und Einfügeposition.")
		return
	}
	day, ok := p.optionalDay(task.Day)
	if !ok {
		return
	}
	id, err := p.store.SaveTask(p.r.Context(), p.account, task, day, input.Placement == "top")
	p.answer(map[string]int64{"id": id}, err)
}

func taskMove(p planRequest) {
	var input struct {
		ID     int64   `json:"id"`
		Day    *string `json:"day"`
		Before *int64  `json:"before"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if day, ok := p.optionalDay(input.Day); ok {
		p.answer(nil, p.store.MoveTask(p.r.Context(), p.account, input.ID, day, input.Before))
	}
}

func taskComplete(p planRequest) {
	var input struct {
		ID       int64 `json:"id"`
		Complete bool  `json:"complete"`
	}
	if decode(p.w, p.r, &input) {
		p.answer(nil, p.store.CompleteTask(p.r.Context(), p.account, input.ID, input.Complete))
	}
}

func taskDelete(p planRequest) {
	var input struct {
		ID int64 `json:"id"`
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	if input.ID < 1 {
		p.invalid("Wähle eine Aufgabe aus.")
		return
	}
	p.answer(nil, p.store.DeleteTask(p.r.Context(), p.account, input.ID))
}

func goalsRead(p planRequest) {
	day, ok := p.requestedDay(p.r.URL.Query().Get("day"))
	if !ok {
		return
	}
	goals, err := p.store.Goals(p.r.Context(), p.account, monday(day), p.r.URL.Query().Get("progress") == "1")
	p.answer(goals, err)
}

func goalSave(p planRequest) {
	var goal store.Goal
	if !decode(p.w, p.r, &goal) {
		return
	}
	goal.Title = strings.TrimSpace(goal.Title)
	if goal.Title == "" || utf8.RuneCountInString(goal.Title) > 120 || goal.TargetMinutes < 0 || goal.TargetMinutes > 10080 {
		p.invalid("Prüfe den Titel und das Wochenpensum des Ziels.")
		return
	}
	if !validColor(goal.Color) {
		p.invalid("Wähle eine der verfügbaren Farben.")
		return
	}
	id, err := p.store.SaveGoal(p.r.Context(), p.account, goal, monday(p.today))
	p.answer(map[string]int64{"id": id}, err)
}

func focusLeave(p planRequest) {
	if decode(p.w, p.r, &struct{}{}) {
		p.answer(nil, p.store.PauseActiveTimer(p.r.Context(), p.account))
	}
}

func focusRead(p planRequest) {
	var preferredTask int64
	params := p.r.URL.Query()
	raw := params.Get("taskId")
	goalOnly := raw == ""
	if goalOnly {
		raw = params.Get("goalTaskId")
	}
	if raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			p.invalid("Wähle eine gültige Aufgabe.")
			return
		}
		preferredTask = id
	}
	p.answerFocus(preferredTask, goalOnly)
}

func (p planRequest) answerFocus(preferredTask int64, goalOnly bool) {
	if err := p.store.Materialize(p.r.Context(), p.account, p.today, p.today.AddDate(0, 0, 1)); err != nil {
		p.answer(nil, err)
		return
	}
	focus, err := p.store.Focus(p.r.Context(), p.account, p.today, preferredTask, goalOnly)
	p.answer(focus, err)
}

func focusStatus(p planRequest) {
	status, err := p.store.TimerStatus(p.r.Context(), p.account)
	p.answer(status, err)
}

func focusStart(p planRequest) {
	var input struct {
		Previous int64  `json:"previous"`
		Note     string `json:"note"`
		TaskID   int64  `json:"taskId"`
	}
	if decodeLimit(p.w, p.r, &input, 400<<10) {
		if !validBookingNote(p, input.Note) {
			return
		}
		err := p.store.StartTimer(p.r.Context(), p.account, input.TaskID, p.today, input.Previous, input.Note)
		if err != nil {
			p.answer(nil, err)
			return
		}
		p.answerFocus(input.TaskID, false)
	}
}

func focusPause(p planRequest) {
	var input struct {
		EntryID int64 `json:"entryId"`
	}
	if decode(p.w, p.r, &input) {
		taskID, err := p.store.PauseTimer(p.r.Context(), p.account, input.EntryID)
		if err != nil {
			p.answer(nil, err)
			return
		}
		p.answerFocus(taskID, false)
	}
}

func focusPomodoro(p planRequest) {
	var input store.PomodoroChange
	if !decode(p.w, p.r, &input) {
		return
	}
	if input.TaskID <= 0 {
		p.invalid("Wähle eine gültige Aufgabe.")
		return
	}
	switch input.Action {
	case "settings":
		if input.WorkMinutes < 1 || input.WorkMinutes > 180 || input.BreakMinutes < 1 || input.BreakMinutes > 60 ||
			!validPomodoroSound(input.Sound) {
			p.invalid("Wähle 1 bis 180 Minuten Arbeit, 1 bis 60 Minuten Pause und einen verfügbaren Signalton.")
			return
		}
	case "enable":
		if input.Enabled == nil {
			p.invalid("Wähle, ob Pomodoro aktiv sein soll.")
			return
		}
	case "break", "reset":
		if input.PhaseID <= 0 {
			p.invalid("Wähle die aktuelle Pomodoro-Phase.")
			return
		}
	default:
		p.invalid("Diese Pomodoro-Aktion ist unbekannt.")
		return
	}
	if err := p.store.ChangePomodoro(p.r.Context(), p.account, input, p.today); err != nil {
		p.answer(nil, err)
		return
	}
	p.answerFocus(input.TaskID, false)
}

func validPomodoroSound(sound string) bool {
	switch sound {
	case "soft", "bell", "wood", "glass", "chord", "off":
		return true
	default:
		return false
	}
}

func logRead(p planRequest) {
	day, ok := p.requestedDay(p.r.URL.Query().Get("day"))
	if !ok {
		return
	}
	start, days := monday(day), 7
	if p.r.URL.Query().Get("period") == "day" {
		start, days = day, 1
	}
	end := start.AddDate(0, 0, days)
	entries, err := p.store.Entries(p.r.Context(), p.account, start, end)
	if err != nil {
		p.answer(nil, err)
		return
	}
	running, err := p.store.RunningEntry(p.r.Context(), p.account, start, end)
	var mergeMinutes int
	if err == nil && p.r.URL.Query().Get("summary") != "week" {
		mergeMinutes, _, err = p.store.TimerSettings(p.r.Context(), p.account)
	}
	var weekGoalSeconds *int64
	if err == nil && p.r.URL.Query().Get("summary") == "week" {
		week := monday(day)
		var seconds int64
		seconds, err = p.store.GoalSeconds(p.r.Context(), p.account, week, week.AddDate(0, 0, 7))
		weekGoalSeconds = &seconds
	}
	p.answer(map[string]any{"day": day.Format(dateFormat), "start": start.Format(dateFormat), "entries": entries, "running": running, "mergeMinutes": mergeMinutes,
		"days": calendarDays(start, days, entries), "now": time.Now().UTC(), "weekGoalSeconds": weekGoalSeconds}, err)
}

func bookingTime(raw string, zone *time.Location) (time.Time, bool) {
	if instant, err := time.Parse(time.RFC3339, raw); err == nil {
		return instant, instant.Year() >= 1 && instant.Year() <= 9998
	}
	const wallClock = "2006-01-02T15:04"
	instant, err := time.ParseInLocation(wallClock, raw, zone)
	return instant, err == nil && instant.Year() >= 1 && instant.Year() <= 9998 && instant.Format(wallClock) == raw
}

func logSave(p planRequest) {
	var input struct {
		Note   string `json:"note"`
		Merge  bool   `json:"merge"`
		ID     int64  `json:"id"`
		TaskID int64  `json:"taskId"`
		Start  string `json:"start"`
		End    string `json:"end"`
	}
	if !decodeLimit(p.w, p.r, &input, 400<<10) {
		return
	}
	start, startOK := bookingTime(input.Start, p.zone)
	end, endOK := bookingTime(input.End, p.zone)
	if !startOK || !endOK || !start.Before(end) || start.After(time.Now()) {
		p.invalid("Der Start darf nicht in der Zukunft liegen. Das Ende muss nach dem Start liegen.")
		return
	}
	if !validBookingNote(p, input.Note) {
		return
	}
	p.answer(nil, p.store.SaveEntry(p.r.Context(), p.account, store.Entry{ID: input.ID, TaskID: input.TaskID, Start: start, End: end, Note: input.Note}, input.Merge))
}

func reviewRead(p planRequest) {
	day, ok := p.requestedDay(p.r.URL.Query().Get("day"))
	if !ok {
		return
	}
	week := monday(day)
	review, err := p.store.Review(p.r.Context(), p.account, week, week, week.AddDate(0, 0, 7))
	if err != nil {
		p.answer(nil, err)
		return
	}
	trend, err := p.store.Trend(p.r.Context(), p.account, week)
	if err != nil {
		p.answer(nil, err)
		return
	}
	entries, err := p.store.Entries(p.r.Context(), p.account, week, week.AddDate(0, 0, 7))
	p.answer(struct {
		Activities []activityTime    `json:"activities"`
		Week       string            `json:"week"`
		Trend      []store.TrendWeek `json:"trend"`
		Days       []calendarDay     `json:"days"`
		Today      string            `json:"today"`
		store.Review
	}{Activities: activityTotals(entries), Week: week.Format(dateFormat), Trend: trend, Days: calendarDays(week, 7, entries),
		Today: p.today.Format(dateFormat), Review: review}, err)
}

type activityTime struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Seconds int64  `json:"seconds"`
}

// Entries already carry only the seconds inside the requested week.
func activityTotals(entries []store.Entry) []activityTime {
	totals := []activityTime{}
	index := make(map[int64]int)
	for _, entry := range entries {
		if !entry.Activity {
			continue
		}
		i, ok := index[entry.TaskID]
		if !ok {
			i = len(totals)
			index[entry.TaskID] = i
			totals = append(totals, activityTime{ID: entry.TaskID, Title: entry.TaskTitle})
		}
		totals[i].Seconds += entry.Seconds
	}
	return totals
}

type calendarDay struct {
	Date         string    `json:"date"`
	Start        time.Time `json:"start"`
	End          time.Time `json:"end"`
	GoalSeconds  int64     `json:"goalSeconds"`
	OtherSeconds int64     `json:"otherSeconds"`
}

func calendarDays(start time.Time, count int, entries []store.Entry) []calendarDay {
	days := make([]calendarDay, 0, count)
	for i := 0; i < count; i++ {
		day := start.AddDate(0, 0, i)
		item := calendarDay{Date: day.Format(dateFormat), Start: day, End: day.AddDate(0, 0, 1)}
		for _, entry := range entries {
			started := entry.Start
			if started.Before(item.Start) {
				started = item.Start
			}
			stopped := entry.End
			if stopped.After(item.End) {
				stopped = item.End
			}
			if stopped.After(started) {
				seconds := int64(stopped.Sub(started) / time.Second)
				if entry.GoalTitle != nil {
					item.GoalSeconds += seconds
				} else {
					item.OtherSeconds += seconds
				}
			}
		}
		days = append(days, item)
	}
	return days
}

func reviewSave(p planRequest) {
	var input struct {
		Week string `json:"week"`
		store.Reflection
	}
	if !decode(p.w, p.r, &input) {
		return
	}
	week, ok := p.requestedDay(input.Week)
	if !ok {
		return
	}
	if input.Week == "" || week.Weekday() != time.Monday || len(input.Wins) > 2048 || len(input.Obstacles) > 2048 || len(input.NextSteps) > 2048 {
		p.invalid("Der Rückblick braucht einen Wochenbeginn am Montag. Jeder Text darf höchstens 2.048 Bytes enthalten.")
		return
	}
	p.answer(nil, p.store.SaveReflection(p.r.Context(), p.account, week, input.Reflection))
}
