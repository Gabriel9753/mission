package httpapp

import (
	"testing"
	"time"

	"mission/internal/store"
)

func TestBookingTimeAcrossClockChange(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := bookingTime("2025-03-30T02:30", berlin); ok {
		t.Fatal("nonexistent local time was accepted")
	}
	start, startOK := bookingTime("2025-10-26T02:30:00+02:00", berlin)
	end, endOK := bookingTime("2025-10-26T02:30:00+01:00", berlin)
	if !startOK || !endOK || end.Sub(start) != time.Hour {
		t.Fatalf("expected one elapsed hour during the repeated local hour, got %v to %v", start, end)
	}
}

func TestCalendarBucketsSplitAtLocalMidnight(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	sunday := time.Date(2025, time.October, 26, 0, 0, 0, 0, berlin)
	monday := sunday.AddDate(0, 0, 1)
	goal := "Lernprojekt"
	days := calendarDays(sunday, 2, []store.Entry{
		{Start: monday.Add(-15 * time.Minute), End: monday.Add(30 * time.Minute), GoalTitle: &goal},
		{Start: monday.Add(time.Hour), End: monday.Add(70 * time.Minute)},
	})
	if len(days) != 2 || days[0].End.Sub(days[0].Start) != 25*time.Hour ||
		days[0].GoalSeconds != 900 || days[1].GoalSeconds != 1800 || days[1].OtherSeconds != 600 {
		t.Fatalf("unexpected calendar buckets: %+v", days)
	}
}

func TestMondayPreservesLocalWeekBoundary(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	sunday := time.Date(2025, time.March, 30, 0, 0, 0, 0, berlin)
	start := monday(sunday)
	if start.Format(dateFormat) != "2025-03-24" || start.AddDate(0, 0, 7).Sub(start) != 167*time.Hour {
		t.Fatalf("expected a 167-hour week beginning March 24, got %v", start)
	}
}

func TestActivityTotalsKeepDistinctActivitiesAndIgnoreTasks(t *testing.T) {
	result := activityTotals([]store.Entry{
		{TaskID: 1, TaskTitle: "Meeting", Activity: true, Seconds: 1800},
		{TaskID: 1, TaskTitle: "Meeting", Activity: true, Seconds: 300},
		{TaskID: 2, TaskTitle: "Meeting", Activity: true, Seconds: 420},
		{TaskID: 3, TaskTitle: "Meeting", Seconds: 900},
	})
	if len(result) != 2 || result[0].Seconds != 2100 || result[1].Seconds != 420 {
		t.Fatal(result)
	}
}
