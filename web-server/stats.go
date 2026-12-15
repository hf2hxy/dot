package main

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// Data is dot's Analytics data, the same JSON the app keeps in
// stats.json (internal/stats.Data). It holds counts and times only,
// never notebook content.
type Data struct {
	Version int `json:"version"`
	// Since is the first day counted (YYYY-MM-DD, the user's local date).
	Since string `json:"since"`
	// Days is active seconds per day.
	Days map[string]int64 `json:"days"`
	// Hours is active seconds by hour of the day, all days together.
	Hours [24]int64 `json:"hours"`
	// Counts are events ("stroke", "pen.Fountain", "page.add", ...).
	Counts map[string]int64 `json:"counts"`
	// Peaks are the largest values seen of things that can go down.
	Peaks map[string]int64 `json:"peaks"`
	// Badges earned: badge id → day earned.
	Badges map[string]string `json:"badges"`
}

// activeDay is how much use makes a day count (as in the app).
const activeDay = 60 // seconds

const dateLayout = "2006-01-02"

// Limits on what an upload may hold, far above real use.
const (
	maxKeys   = 2000
	maxKeyLen = 64
)

func (d *Data) init() {
	if d.Days == nil {
		d.Days = map[string]int64{}
	}
	if d.Counts == nil {
		d.Counts = map[string]int64{}
	}
	if d.Peaks == nil {
		d.Peaks = map[string]int64{}
	}
	if d.Badges == nil {
		d.Badges = map[string]string{}
	}
}

// Merge folds b into a the way the app merges its own two copies: each
// number keeps the larger value and each badge its earliest date. So an
// upload can only add progress, never lose it, sending the same data
// twice changes nothing, and two computers' data combine.
func Merge(a *Data, b Data) {
	a.init()
	a.Version = max(a.Version, b.Version)
	if b.Since != "" && (a.Since == "" || b.Since < a.Since) {
		a.Since = b.Since
	}
	for k, v := range b.Days {
		a.Days[k] = max(a.Days[k], v)
	}
	for i, v := range b.Hours {
		a.Hours[i] = max(a.Hours[i], v)
	}
	for k, v := range b.Counts {
		a.Counts[k] = max(a.Counts[k], v)
	}
	for k, v := range b.Peaks {
		a.Peaks[k] = max(a.Peaks[k], v)
	}
	for k, v := range b.Badges {
		if old, ok := a.Badges[k]; !ok || v < old {
			a.Badges[k] = v
		}
	}
}

// Validate rejects data that can't have come from dot.
func (d Data) Validate() error {
	if d.Since != "" {
		if _, err := time.Parse(dateLayout, d.Since); err != nil {
			return fmt.Errorf("since: %q is not a date", d.Since)
		}
	}
	if len(d.Days)+len(d.Counts)+len(d.Peaks)+len(d.Badges) > maxKeys {
		return errors.New("too many entries")
	}
	for k, v := range d.Days {
		if _, err := time.Parse(dateLayout, k); err != nil {
			return fmt.Errorf("days: %q is not a date", k)
		}
		if v < 0 || v > 86400 {
			return fmt.Errorf("days: %s has %d seconds", k, v)
		}
	}
	for _, v := range d.Hours {
		if v < 0 {
			return errors.New("hours: negative")
		}
	}
	for _, m := range []map[string]int64{d.Counts, d.Peaks} {
		for k, v := range m {
			if len(k) == 0 || len(k) > maxKeyLen || v < 0 {
				return fmt.Errorf("bad entry %q", k)
			}
		}
	}
	for k, v := range d.Badges {
		if len(k) == 0 || len(k) > maxKeyLen {
			return fmt.Errorf("badges: bad id %q", k)
		}
		if _, err := time.Parse(dateLayout, v); err != nil {
			return fmt.Errorf("badges: %q is not a date", v)
		}
	}
	return nil
}

// Totals are the figures kept beside the data for sorting and showing.
type Totals struct {
	TotalSeconds  int64
	ActiveDays    int
	LongestStreak int
	Strokes       int64
	Badges        int
}

// Totals works out d's totals.
func (d Data) Totals() Totals {
	t := Totals{Strokes: d.Counts["stroke"], Badges: len(d.Badges)}
	var active []time.Time
	for k, v := range d.Days {
		t.TotalSeconds += v
		if v >= activeDay {
			if day, err := time.Parse(dateLayout, k); err == nil {
				active = append(active, day)
			}
		}
	}
	t.ActiveDays = len(active)
	sort.Slice(active, func(i, j int) bool { return active[i].Before(active[j]) })
	run := 0
	for i, day := range active {
		if i > 0 && day.Sub(active[i-1]) == 24*time.Hour {
			run++
		} else {
			run = 1
		}
		t.LongestStreak = max(t.LongestStreak, run)
	}
	return t
}
