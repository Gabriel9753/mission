package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Run against a disposable PostgreSQL database. Each run has its own schema.
func TestActivityWorkflow(t *testing.T) {
	url := os.Getenv("MISSION_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set MISSION_TEST_DATABASE_URL for PostgreSQL integration tests")
	}
	ctx := context.Background()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := pgxpool.ParseConfig(url)
	check(err)
	schema := "test_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	check(err)
	defer db.Close()
	_, err = db.Exec(ctx, "CREATE SCHEMA "+schema)
	check(err)
	defer db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE")
	check(Migrate(ctx, db))
	p := Planner{DB: db}
	var user int64
	check(db.QueryRow(ctx, `INSERT INTO accounts(username,password_hash) VALUES ('tester','x') RETURNING id`).Scan(&user))
	day := time.Now().UTC().Truncate(24 * time.Hour)
	goal, err := p.SaveGoal(ctx, user, Goal{Title: "Team", Color: "blue"}, day.AddDate(0, 0, -(int(day.Weekday())+6)%7))
	check(err)
	a, err := p.SaveTask(ctx, user, Task{Title: "Stand-up", Activity: true, GoalID: &goal}, nil, false)
	check(err)
	b, err := p.SaveTask(ctx, user, Task{Title: "Test"}, &day, false)
	check(err)
	check(p.AssignGoal(ctx, user, b, goal))
	tasks, err := p.Tasks(ctx, user, nil, nil, false)
	check(err)
	if len(tasks) > 0 || p.CompleteTask(ctx, user, a, true) == nil {
		t.Fatal("activity treated as inbox task")
	}
	collectionID, err := p.SaveIdeaCollection(ctx, user, 0, "Freigabe", "")
	check(err)
	_, err = db.Exec(ctx, `INSERT INTO accounts(username,password_hash,disabled_at) VALUES ('friend','x',NULL),('inactive','x',now())`)
	check(err)
	people, err := p.IdeaCollectionMembers(ctx, user, collectionID, true)
	check(err)
	if len(people) != 1 || people[0].Username != "friend" {
		t.Fatal(people)
	}
	check(p.SetIdeaCollectionMember(ctx, user, collectionID, "friend", false, false, false))
	people, err = p.IdeaCollectionMembers(ctx, user, collectionID, true)
	check(err)
	if len(people) != 0 {
		t.Fatal(people)
	}
	minimum := 2
	check(p.SaveTimerSettings(ctx, user, 5, &minimum))
	check(p.StartTimer(ctx, user, a, day, 0, ""))
	short, err := p.Focus(ctx, user, day, 0, false)
	check(err)
	_, err = p.PauseTimer(ctx, user, *short.EntryID)
	check(err)
	var countShort int
	check(db.QueryRow(ctx, "SELECT count(*) FROM time_entries WHERE account_id=$1", user).Scan(&countShort))
	if countShort != 0 {
		t.Fatal("short timer was saved")
	}
	// A manual minute must survive the same minimum that rejected the timer.
	manual := Entry{TaskID: b, Start: day.Add(-time.Hour), End: day.Add(-59 * time.Minute)}
	check(p.SaveEntry(ctx, user, manual, false))
	check(p.SaveTaskNotes(ctx, user, b, "Notiz"))
	booked, err := p.Entries(ctx, user, manual.Start, manual.End)
	check(err)
	if len(booked) != 1 || booked[0].TaskNote != "Notiz" || booked[0].Note != "" {
		t.Fatal(booked)
	}
	_, err = db.Exec(ctx, "DELETE FROM time_entries WHERE account_id=$1", user)
	check(err)
	minimum = 0
	check(p.SaveTimerSettings(ctx, user, 5, &minimum))
	// Paused work remains fixed, even across a break shorter than the calendar threshold.
	check(p.StartTimer(ctx, user, b, day, 0, ""))
	active, err := p.TimerStatus(ctx, user)
	check(err)
	_, err = db.Exec(ctx, `UPDATE time_entries SET started_at=now()-interval '65 seconds', ended_at=now()-interval '5 seconds' WHERE id=$1`, *active.EntryID)
	check(err)
	paused, err := p.Focus(ctx, user, day, b, false)
	check(err)
	if paused.EntryID != nil || paused.StartedAt != nil || paused.TrackedSeconds != 60 {
		t.Fatal(paused)
	}
	check(p.StartTimer(ctx, user, b, day, 0, ""))
	continued, err := p.Focus(ctx, user, day, b, false)
	check(err)
	if continued.TrackedSeconds != 60 || continued.StartedAt.Before(paused.Now) {
		t.Fatal(continued)
	}
	check(p.PauseActiveTimer(ctx, user))
	_, err = db.Exec(ctx, "DELETE FROM time_entries WHERE account_id=$1", user)
	check(err)
	// Simulate resuming after four minutes, then switching to another task.
	check(p.StartTimer(ctx, user, a, day, 0, "Planung"))
	f, err := p.Focus(ctx, user, day, 0, false)
	check(err)
	if !f.Task.Activity || f.EntryNote != "Planung" {
		t.Fatal(f)
	}
	_, err = p.PauseTimer(ctx, user, *f.EntryID)
	check(err)
	_, err = db.Exec(ctx, `UPDATE time_entries SET started_at=now()-interval '10 minutes', ended_at=now()-interval '4 minutes' WHERE id=$1`, *f.EntryID)
	check(err)
	check(p.StartTimer(ctx, user, a, day, 0, ""))
	f, err = p.Focus(ctx, user, day, 0, false)
	check(err)
	if time.Since(*f.StartedAt) > time.Minute || f.EntryNote != "" {
		t.Fatal("resuming included paused time or copied the earlier note")
	}
	if p.StartTimer(ctx, user, -1, day, *f.EntryID, "") == nil {
		t.Fatal("invalid switch")
	}
	status, err := p.TimerStatus(ctx, user)
	check(err)
	if status.EntryID == nil || *status.EntryID != *f.EntryID {
		t.Fatal("failed switch stopped timer")
	}
	check(p.StartTimer(ctx, user, b, day, *f.EntryID, ""))
	check(p.PauseActiveTimer(ctx, user))
	check(p.StartTimer(ctx, user, a, day, 0, ""))
	check(p.PauseActiveTimer(ctx, user))
	history, err := p.ActivityHistory(ctx, user, a)
	check(err)
	if len(history) != 3 || history[2].Note != "Planung" || history[2].Seconds != 360 || !history[2].Timed {
		t.Fatal(history)
	}
	opts, err := p.TaskOptions(ctx, user, day)
	check(err)
	if len(opts) != 2 || len(opts[0].Recent) != 3 {
		t.Fatal(opts)
	}
	minutes, _, err := p.TimerSettings(ctx, user)
	check(err)
	if minutes != 5 {
		t.Fatal(minutes)
	}
	check(p.SaveTimerSettings(ctx, user, 0, nil))
	check(p.StartTimer(ctx, user, a, day, 0, ""))
	check(p.PauseActiveTimer(ctx, user))
	more, err := p.ActivityHistory(ctx, user, a)
	check(err)
	if len(more) != 4 {
		t.Fatal("merge disabled", more)
	}
	check(p.RemoveEntry(ctx, user, history[0].ID, false))
	check(p.RemoveEntry(ctx, user, history[0].ID, true))
	check(p.PurgeRemovedEntries(ctx))

	// An edit spanning a second block must retain the union, goal and both notes.
	early := day.Add(-time.Hour * 10)
	check(p.SaveEntry(ctx, user, Entry{TaskID: a, Start: early, End: early.Add(time.Hour), Note: "first"}, false))
	check(p.SaveEntry(ctx, user, Entry{TaskID: a, Start: early.Add(2 * time.Hour), End: early.Add(3 * time.Hour), Note: "second"}, false))
	blocks, err := p.Entries(ctx, user, early, early.Add(4*time.Hour))
	check(err)
	edit := blocks[1]
	edit.End = early.Add(150 * time.Minute)
	if !errors.Is(p.SaveEntry(ctx, user, edit, false), ErrMerge) {
		t.Fatal("missing confirmation for edit")
	}
	check(p.SaveEntry(ctx, user, edit, true))
	blocks, err = p.Entries(ctx, user, early, early.Add(4*time.Hour))
	check(err)
	if len(blocks) != 1 || blocks[0].ID != edit.ID || blocks[0].Seconds != 10800 || blocks[0].Note != "first\nsecond" {
		t.Fatal(blocks)
	}
	review, err := p.Review(ctx, user, day, early, early.Add(4*time.Hour))
	check(err)
	if review.GoalSeconds != 10800 {
		t.Fatal("activity missing in review", review)
	}

	start := day.Add(-time.Hour * 3)
	entry := Entry{TaskID: a, Start: start, End: start.Add(time.Hour), Note: "A"}
	check(p.SaveEntry(ctx, user, entry, false))
	entry.Start = start.Add(time.Minute * 30)
	entry.End = start.Add(time.Hour * 2)
	entry.Note = "B"
	if !errors.Is(p.SaveEntry(ctx, user, entry, false), ErrMerge) {
		t.Fatal("missing merge confirmation")
	}
	check(p.SaveEntry(ctx, user, entry, true))
	entries, err := p.Entries(ctx, user, start, day)
	check(err)
	if len(entries) != 1 || entries[0].Seconds != 7200 || entries[0].Note != "B\nA" {
		t.Fatal(entries)
	}
	entry.TaskID = b
	if !errors.Is(p.SaveEntry(ctx, user, entry, true), ErrOverlap) {
		t.Fatal("different tasks merged")
	}
	entry.Start = time.Now()
	entry.End = entry.Start.Add(time.Hour)
	check(p.StartTimer(ctx, user, b, day, 0, ""))
	f, err = p.Focus(ctx, user, day, 0, false)
	check(err)
	entry.Start = *f.StartedAt
	if !errors.Is(p.SaveEntry(ctx, user, entry, false), ErrMerge) {
		t.Fatal("expected confirmation for running timer")
	}
	check(p.SaveEntry(ctx, user, entry, true))
	if !errors.Is(p.StartTimer(ctx, user, a, day, 0, ""), ErrOverlap) {
		t.Fatal("double booking")
	}
	idea, err := p.SaveIdeaInCollection(ctx, user, 0, "Text  ", []IdeaUpload{{Name: "test.png", Mime: "image/png", Data: []byte{1}}}, nil, pgtype.UUID{}, nil, "Titel")
	check(err)
	if idea.Title != "Titel" || idea.Body != "Text  " {
		t.Fatal(idea)
	}
	files, err := p.Files(ctx, user)
	check(err)
	check(p.ManageFile(ctx, user, files[0].ID, "neu.png"))
	var second int64
	check(db.QueryRow(ctx, `INSERT INTO accounts(username,password_hash) VALUES ('second','x') RETURNING id`).Scan(&second))
	if p.ManageFile(ctx, second, files[0].ID, "") == nil {
		t.Fatal("unauthorized file access")
	}
	raw, err := p.ExportWorkspace(ctx, user, true)
	check(err)
	var data WorkspaceData
	check(json.Unmarshal(raw, &data))
	_, err = p.ImportWorkspace(ctx, second, data, make([]byte, 32))
	check(err)
	imported, err := p.Ideas(ctx, second, -1, false)
	check(err)
	if len(imported) != 1 || imported[0].Title != "Titel" || imported[0].Files[0].Name != "neu.png" {
		t.Fatal(imported)
	}
	opts, err = p.TaskOptions(ctx, second, day)
	check(err)
	if !opts[0].Activity {
		t.Fatal("activity lost on import")
	}
	check(p.ManageFile(ctx, second, imported[0].Files[0].ID, ""))
	check(p.DeleteIdea(ctx, user, idea.ID, false))
	files, err = p.Files(ctx, user)
	check(err)
	if len(files) != 0 {
		t.Fatal("orphaned file")
	}
	_, err = p.ExportWorkspace(ctx, user, true)
	check(err)
}
