package web

import (
	"io"
	"math"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/limits"
	"github.com/dogukanoklu/burnmint/internal/model"
)

// limitsData is read by the limit meter of a live report. Times are minutes
// since 1970 on the local clock, like those of usageData.
type limitsData struct {
	Now      int64
	Pending  bool // a tool has not answered yet
	Filtered bool // the report lacks logs, so its turns do not tell what used a limit
	Pools    []limitPool
	Failed   []string // titles of installed tools without any values
}

type limitPool struct {
	ID       string
	Provider string
	Tool     string // title
	Short    string // name in the header
	Group    string
	Plan     string
	Models   []string // prefixes of the models that count; nil for all
	Age      int64    // minutes since the values were read
	Outdated bool     // the last request failed, so the values are older ones
	Windows  []limitWindow
}

type limitWindow struct {
	ID      string
	Kind    string
	Model   string
	Used    int   // percent
	Elapsed int   // percent of the window that has passed; -1 if unknown
	Start   int64 // 0 if unknown
	Resets  int64 // 0 if unknown
	Full    int64 // when it is full at this pace; 0 if not before it resets
	Expired bool  // reset after its value was read
}

// LimitsJSON writes the limits that a live report shows. Pending tells that a
// first answer is still to come, and filtered that the report lacks some logs.
func LimitsJSON(w io.Writer, reports []limits.Report, pending, filtered bool, now time.Time, location *time.Location) error {
	d := Data{Location: location}
	data := limitsData{Now: d.minutes(now), Pending: pending, Filtered: filtered, Pools: []limitPool{}}
	for _, r := range reports {
		if len(r.Pools) == 0 {
			data.Failed = append(data.Failed, r.Title)
			continue
		}
		for _, p := range r.Pools {
			data.Pools = append(data.Pools, d.limitPool(r, p, now))
		}
	}
	return writeJSON(w, data)
}

func (d Data) limitPool(r limits.Report, p model.LimitPool, now time.Time) limitPool {
	short, _, _ := strings.Cut(r.Title, " ")
	if p.Group != "" {
		short = strings.ReplaceAll(p.Group, " and ", "+")
	}
	pool := limitPool{
		ID: r.Name + "|" + p.Group, Provider: r.Name, Tool: r.Title, Short: short,
		Group: p.Group, Plan: p.Plan, Models: p.Models,
		Age: max(0, int64(now.Sub(p.FetchedAt)/time.Minute)), Outdated: r.Err != nil,
	}
	for _, w := range p.Windows {
		window := limitWindow{
			ID: pool.ID + "|" + string(w.Kind) + "|" + w.Model, Kind: string(w.Kind), Model: w.Model,
			Used: int(math.Round(w.Used)), Elapsed: -1, Expired: limits.Expired(w, now),
		}
		if !w.ResetsAt.IsZero() {
			window.Resets = d.minutes(w.ResetsAt)
			if length := w.Kind.Length(); length > 0 {
				window.Start = d.minutes(w.ResetsAt.Add(-length))
			}
		}
		if elapsed, ok := limits.Elapsed(w, now); ok {
			window.Elapsed = int(math.Round(elapsed * 100))
		}
		if full, ok := limits.FullAt(w, p.FetchedAt, now); ok {
			window.Full = d.minutes(full)
		}
		pool.Windows = append(pool.Windows, window)
	}
	return pool
}
