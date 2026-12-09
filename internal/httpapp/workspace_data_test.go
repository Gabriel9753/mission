package httpapp

import (
	"testing"
	"time"

	"mission/internal/store"
)

func TestWorkspaceCSVRoundTrip(t *testing.T) {
	day := "2026-11-19"
	goal := int64(1)
	data := store.WorkspaceData{
		Version: 1,
		Goals:   []store.DataGoal{{ID: goal, Title: "Projekt"}},
		Tasks: []store.DataTask{{Task: store.Task{ID: 2, Title: "=Budget, netto", Notes: "'Erste Zeile\nZweite Zeile",
			Day: &day, GoalID: &goal}}},
	}
	output := workspaceCSV(data)
	imported, err := readWorkspaceCSV(output, time.Now().UTC())
	if err != nil || !validWorkspace(imported) || len(imported.Tasks) != 1 || len(imported.Goals) != 1 {
		t.Fatalf("invalid CSV round trip: %v", err)
	}
	task := imported.Tasks[0]
	if task.Title != data.Tasks[0].Title || task.Notes != data.Tasks[0].Notes || *task.Day != day || imported.Goals[0].Title != "Projekt" {
		t.Fatalf("CSV lost task fields: %+v", task)
	}
	if got := csvText("  =Eingabe"); got != "'  =Eingabe" {
		t.Fatalf("formula prefix not escaped: %q", got)
	}
}
