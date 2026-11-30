package main

import (
	"errors"
	"testing"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

func TestLessonDateRangeUsesMoscowMidnight(t *testing.T) {
	from, to, err := lessonDateRange("2026-11-30", "2026-12-07")
	if err != nil {
		t.Fatal(err)
	}
	if got := from.UTC().Format(time.RFC3339); got != "2026-11-29T21:00:00Z" {
		t.Errorf("from = %s", got)
	}
	if got := to.UTC().Format(time.RFC3339); got != "2026-12-06T21:00:00Z" {
		t.Errorf("to = %s", got)
	}
}

func TestLessonDateRangeRejectsInvalidDates(t *testing.T) {
	for _, dates := range [][2]string{
		{"", "2026-12-07"},
		{"2026-11-31", "2026-12-07"},
		{"2026-12-07", "2026-12-07"},
		{"2026-12-07", "2026-12-06"},
		{"2026-12-01", "2027-01-02"},
	} {
		if _, _, err := lessonDateRange(dates[0], dates[1]); !errors.Is(err, db.ErrValidation) {
			t.Errorf("from %q to %q: got %v", dates[0], dates[1], err)
		}
	}
}
