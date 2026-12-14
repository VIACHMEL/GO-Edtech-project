package main

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"

	"github.com/VIACHMEL/GO-Edtech-project/backend/internal/db"
)

type slotQuery struct {
	from, to    time.Time
	open, close time.Time
	length, gap time.Duration
}

type lessonSlots struct {
	Google bool     `json:"google"`
	Slots  []string `json:"slots"`
}

func parseSlotQuery(q url.Values) (slotQuery, error) {
	var p slotQuery
	var err error
	p.from, p.to, err = lessonDateRange(q.Get("from"), q.Get("to"), q.Get("timezone"))
	if err != nil {
		return p, err
	}
	p.open, err = time.Parse("15:04", q.Get("open"))
	if err != nil {
		return p, db.ErrValidation
	}
	p.close, err = time.Parse("15:04", q.Get("close"))
	if err != nil || !p.open.Before(p.close) {
		return p, db.ErrValidation
	}
	length, e1 := strconv.Atoi(q.Get("minutes"))
	gap, e2 := strconv.Atoi(q.Get("gap"))
	if e1 != nil || e2 != nil || length < 1 || length > 1440 || gap < 0 || gap > 120 {
		return p, db.ErrValidation
	}
	p.length, p.gap = time.Duration(length)*time.Minute, time.Duration(gap)*time.Minute
	return p, nil
}

func (g *googleCalendar) findSlots(ctx context.Context, teacher int64, q url.Values) (lessonSlots, error) {
	var result lessonSlots
	p, err := parseSlotQuery(q)
	if err != nil {
		return result, err
	}
	// A lesson on the adjacent day can still overlap the requested break.
	from, to := p.from.Add(-p.gap), p.to.Add(p.gap)
	busy, err := g.store.GoogleCalendarLocalBusy(ctx, teacher, from, to)
	if err != nil {
		return result, err
	}
	connection, err := g.store.GoogleCalendarConnection(ctx, teacher)
	if err != nil && !errors.Is(err, db.ErrNotFound) {
		return result, err
	}
	if connection.ID != "" {
		if !g.enabled() {
			return result, errGoogleUnavailable
		}
		access, err := g.access(ctx, teacher, connection.Credential)
		if err != nil {
			return result, err
		}
		remote, err := g.busy(ctx, access, from, to, "")
		if err != nil {
			return result, err
		}
		busy = append(busy, remote...)
		result.Google = true
	}
	result.Slots = p.suggestions(time.Now(), busy)
	return result, nil
}

func (p slotQuery) suggestions(now time.Time, busy []db.CalendarInterval) []string {
	for i := range busy {
		busy[i].Start = busy[i].Start.Add(-p.gap)
		busy[i].End = busy[i].End.Add(p.gap)
	}
	free := freeGoogleWindows(p.from, p.to, busy)
	slots := []string{}
	for day := p.from; day.Before(p.to); day = day.AddDate(0, 0, 1) {
		at := func(clock time.Time) time.Time {
			return time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), 0, 0, day.Location())
		}
		finish := at(p.close)
		for start := at(p.open); !start.Add(p.length).After(finish); start = start.Add(15 * time.Minute) {
			if !start.After(now) {
				continue
			}
			for len(free) > 0 && !free[0].End.After(start) {
				free = free[1:]
			}
			if len(free) == 0 {
				return slots
			}
			end := start.Add(p.length)
			if start.Before(free[0].Start) || end.After(free[0].End) {
				continue
			}
			// The form uses local datetime inputs. Avoid ambiguous clock changes.
			_, a := start.Zone()
			_, b := end.Zone()
			if a != b {
				continue
			}
			slots = append(slots, start.Format("2006-01-02T15:04"))
			if len(slots) == 6 {
				return slots
			}
			start = end.Add(p.gap - 15*time.Minute)
		}
	}
	return slots
}
