package antigravity

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
)

func TestLimits(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	const answer = `{"status":"SUCCESS","num_turns":0,"command":{"name":"usage","data":{"groups":[
		{"name":"Gemini Models","buckets":[
			{"id":"gemini-5h","remaining_fraction":0.25,"reset_time":"2026-01-10T15:00:00Z"},
			{"id":"gemini-weekly","window":"weekly","remaining_fraction":0.5,"reset_time":"1970-01-01T00:00:00Z"},
			{"id":"gemini-daily","window":"daily","remaining_fraction":1,"disabled":true}]},
		{"name":"Claude and GPT models","buckets":[{"id":"3p-weekly","window":"weekly","remaining_fraction":0}]},
		{"name":"Used Up Models","buckets":[{"id":"x-weekly","reset_time":"2026-01-10T15:00:00Z"},{"id":"y","remaining_amount":3,"reset_time":"2026-01-10T15:00:00Z"}]},
		{"name":"Empty Models","buckets":[{"id":"x"}]}]}}}`

	p := New("")
	p.tools = limitTools{
		now:  func() time.Time { return now },
		find: func() (string, error) { return "agy", nil },
		run:  func(context.Context, string, ...string) ([]byte, error) { return []byte(answer), nil },
	}
	pools, err := p.Limits(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := []model.LimitPool{
		{Group: "Gemini", Models: []string{"gemini"}, FetchedAt: now, Windows: []model.LimitWindow{
			{Kind: model.WindowFiveHours, Used: 75, ResetsAt: now.Add(3 * time.Hour)},
			{Kind: model.WindowWeekly, Used: 50},
		}},
		{Group: "Claude and GPT", Models: []string{"claude", "gpt"}, FetchedAt: now, Windows: []model.LimitWindow{
			{Kind: model.WindowWeekly, Used: 100},
		}},
		{Group: "Used Up", Models: []string{"claude", "gpt"}, FetchedAt: now, Windows: []model.LimitWindow{
			{Kind: model.WindowWeekly, Used: 100, ResetsAt: now.Add(3 * time.Hour)},
		}},
	}
	if !reflect.DeepEqual(pools, want) {
		t.Errorf("pools = %+v\nwant %+v", pools, want)
	}
}

// A model call counts even if the command failed afterwards.
func TestLimitsNoticesBilledFailure(t *testing.T) {
	p := New("")
	p.tools = limitTools{
		find: func() (string, error) { return "agy", nil },
		run: func(context.Context, string, ...string) ([]byte, error) {
			return []byte(`{"num_turns":1}`), errors.New("exit status 1")
		},
	}
	if _, err := p.Limits(t.Context()); !errors.Is(err, provider.ErrBilled) {
		t.Errorf("error = %v, want %v", err, provider.ErrBilled)
	}
}

func TestLimitsRejectsAnswers(t *testing.T) {
	for _, c := range []struct {
		name, answer string
		is           error
	}{
		{name: "a model answered", answer: `{"status":"SUCCESS","num_turns":1}`, is: provider.ErrBilled},
		{name: "failed", answer: `{"status":"ERROR","num_turns":0}`},
		{name: "no limits", answer: `{"status":"SUCCESS","command":{"name":"usage","data":{"groups":[]}}}`},
		{name: "not JSON", answer: "unknown command"},
	} {
		pools, err := parseUsage([]byte(c.answer), time.Now())
		if err == nil || len(pools) != 0 || c.is != nil && !errors.Is(err, c.is) {
			t.Errorf("%s: pools %+v, error %v", c.name, pools, err)
		}
	}
}
