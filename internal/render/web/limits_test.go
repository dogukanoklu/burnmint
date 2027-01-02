package web

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/limits"
	"github.com/dogukanoklu/burnmint/internal/model"
)

// Only a served report that was asked to may show the usage limits.
func TestReportLimitMeter(t *testing.T) {
	for _, c := range []struct {
		name string
		live *Live
		want bool
	}{
		{name: "a file"},
		{name: "live", live: &Live{Run: "run", Interval: time.Second, Keys: []int{1}}},
		{name: "live with limits", live: &Live{Run: "run", Interval: time.Second, Keys: []int{1}, Limits: true}, want: true},
	} {
		d := testData(t, "en")
		d.Live = c.live
		page := render(t, ReportHTML, d)
		for _, part := range []string{`id="limits"`, `id="limits-popover"`, "const followLimits", ".limits-popover"} {
			if got := strings.Contains(page, part); got != c.want {
				t.Errorf("%s: page has %s: %v, want %v", c.name, part, got, c.want)
			}
		}
	}
}

func TestLimitsJSON(t *testing.T) {
	location := time.FixedZone("test", 3*60*60)
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	reports := []limits.Report{
		{Name: "claude", Title: "Claude Code", Pools: []model.LimitPool{{
			Plan: "Pro", FetchedAt: now.Add(-3 * time.Minute),
			Windows: []model.LimitWindow{
				{Kind: model.WindowFiveHours, Used: 79.6, ResetsAt: now.Add(3 * time.Hour)},
				{Kind: model.WindowWeekly, Model: "Opus", Used: 12, ResetsAt: now.Add(-time.Minute)},
			},
		}}},
		{Name: "antigravity", Title: "Antigravity", Err: errors.New("offline"), Pools: []model.LimitPool{{Group: "Claude and GPT", FetchedAt: now}}},
		{Name: "other", Title: "Other Tool"},
	}
	var b bytes.Buffer
	if err := LimitsJSON(&b, reports, true, false, now, location); err != nil {
		t.Fatal(err)
	}
	var got limitsData
	if err := json.Unmarshal(b.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	minutes := func(at time.Time) int64 { return at.Add(3*time.Hour).Unix() / 60 } // on the local clock
	if got.Now != minutes(now) || !got.Pending || len(got.Pools) != 2 || len(got.Failed) != 1 || got.Failed[0] != "Other Tool" {
		t.Fatalf("limits = %+v", got)
	}
	claude, other := got.Pools[0], got.Pools[1]
	if claude.Short != "Claude" || claude.Age != 3 || claude.Plan != "Pro" || other.Short != "Claude+GPT" || other.Tool != "Antigravity" {
		t.Errorf("pools = %+v", got.Pools)
	}
	if claude.Outdated || !other.Outdated {
		t.Error("only values that could not be updated are outdated")
	}
	five, week := claude.Windows[0], claude.Windows[1]
	if five.Used != 80 || five.Elapsed != 40 || five.Resets != minutes(now.Add(3*time.Hour)) ||
		five.Start != minutes(now.Add(-2*time.Hour)) || five.Full == 0 || five.Expired {
		t.Errorf("open window = %+v", five)
	}
	if !week.Expired || week.Elapsed != -1 || week.Full != 0 || week.ID == five.ID {
		t.Errorf("reset window = %+v", week)
	}
}
