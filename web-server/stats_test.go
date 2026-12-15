package main

import "testing"

func TestMergeKeepsAllProgress(t *testing.T) {
	a := Data{Since: "2026-03-01", Days: map[string]int64{"2026-03-01": 600, "2026-03-02": 100},
		Counts: map[string]int64{"stroke": 50}, Badges: map[string]string{"first": "2026-03-02"}}
	b := Data{Since: "2026-02-20", Days: map[string]int64{"2026-03-02": 300, "2026-03-05": 90},
		Counts: map[string]int64{"stroke": 20, "export": 1}, Badges: map[string]string{"first": "2026-03-01", "week": "2026-03-05"}}
	Merge(&a, b)
	if a.Since != "2026-02-20" || a.Days["2026-03-01"] != 600 || a.Days["2026-03-02"] != 300 || a.Days["2026-03-05"] != 90 {
		t.Fatalf("days/since: %+v", a)
	}
	if a.Counts["stroke"] != 50 || a.Counts["export"] != 1 {
		t.Fatalf("counts: %v", a.Counts)
	}
	if a.Badges["first"] != "2026-03-01" || a.Badges["week"] != "2026-03-05" {
		t.Fatalf("badges: %v", a.Badges)
	}
	before := a.Days["2026-03-02"]
	Merge(&a, b) // the same upload again changes nothing
	if a.Days["2026-03-02"] != before {
		t.Fatal("merge is not idempotent")
	}
}

func TestTotals(t *testing.T) {
	d := Data{Days: map[string]int64{
		"2026-01-01": 120, "2026-01-02": 61, "2026-01-03": 3600, // 3 in a row
		"2026-01-05": 59, // too short to count
		"2026-01-06": 100, "2026-01-07": 100,
	}, Counts: map[string]int64{"stroke": 7}, Badges: map[string]string{"a": "2026-01-01"}}
	got := d.Totals()
	want := Totals{TotalSeconds: 120 + 61 + 3600 + 59 + 200, ActiveDays: 5, LongestStreak: 3, Strokes: 7, Badges: 1}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestValidate(t *testing.T) {
	bad := []Data{
		{Days: map[string]int64{"yesterday": 5}},
		{Days: map[string]int64{"2026-01-01": 90000}},
		{Counts: map[string]int64{"stroke": -1}},
		{Badges: map[string]string{"x": "soon"}},
		{Since: "2026/01/01"},
	}
	for i, d := range bad {
		if d.Validate() == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if err := (Data{Since: "2026-01-01", Days: map[string]int64{"2026-01-01": 60}}).Validate(); err != nil {
		t.Fatal(err)
	}
}
