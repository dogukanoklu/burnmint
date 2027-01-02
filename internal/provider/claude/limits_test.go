package claude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
)

func TestLimits(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	saved := func(at time.Time) string {
		return fmt.Sprintf(`{"oauthAccount":{"organizationType":"claude_pro"},"cachedUsageUtilization":{"fetchedAtMs":%d,`+
			`"utilization":{"five_hour":{"utilization":32,"resets_at":"2026-01-10T15:00:00Z"},`+
			`"seven_day":{"utilization":5,"resets_at":null},"seven_day_opus":null,"seven_day_sonnet":{"utilization":null}}}}`, at.UnixMilli())
	}
	const answer = `{"num_turns":0,"total_cost_usd":0,"is_error":false}`

	for _, c := range []struct {
		name    string
		before  string // of the configuration file; empty for none
		after   string // what the command saves; empty leaves the file
		out     string
		runErr  error
		windows int
		failed  bool
		is      error
	}{
		{name: "new values", after: saved(now), out: answer, windows: 2},
		{name: "values saved recently", before: saved(now.Add(-time.Minute)), out: answer, windows: 2},
		{name: "nothing new", before: saved(now.Add(-time.Hour)), out: answer, windows: 2, failed: true},
		{name: "command failed", before: saved(now.Add(-time.Hour)), runErr: errors.New("offline"), windows: 2, failed: true},
		{name: "not logged in", out: `{"is_error":true}`, failed: true},
		{name: "no limits", out: answer, failed: true},
		{name: "a model answered", before: saved(now), out: `{"num_turns":1}`, failed: true, is: provider.ErrBilled},
		{name: "a model was billed", before: saved(now), out: `{"total_cost_usd":0.07}`, failed: true, is: provider.ErrBilled},
		{name: "not an answer", out: "Usage:", failed: true},
		{name: "billed, then failed", before: saved(now), out: `{"num_turns":1}`, runErr: errors.New("exit status 1"), failed: true, is: provider.ErrBilled},
	} {
		t.Run(c.name, func(t *testing.T) {
			config := filepath.Join(t.TempDir(), ".claude.json")
			write := func(content string) {
				if content == "" {
					return
				}
				if err := os.WriteFile(config, []byte(content), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write(c.before)
			p := New("")
			p.tools = limitTools{
				config: config,
				now:    func() time.Time { return now },
				find:   func() (string, error) { return "claude", nil },
				run: func(_ context.Context, _ string, args ...string) ([]byte, error) {
					if !slices.Contains(args, "/usage") || !slices.Contains(args, "--no-session-persistence") {
						t.Errorf("claude got %q", args)
					}
					write(c.after)
					return []byte(c.out), c.runErr
				},
			}
			pools, err := p.Limits(t.Context())
			if (err != nil) != c.failed || c.is != nil && !errors.Is(err, c.is) {
				t.Fatalf("error = %v, want failed %v", err, c.failed)
			}
			if c.windows == 0 {
				if len(pools) != 0 {
					t.Errorf("pools = %+v, want none", pools)
				}
				return
			}
			if len(pools) != 1 || pools[0].Plan != "Pro" || len(pools[0].Windows) != c.windows {
				t.Fatalf("pools = %+v", pools)
			}
			five, week := pools[0].Windows[0], pools[0].Windows[1]
			if five.Kind != model.WindowFiveHours || five.Used != 32 || !five.ResetsAt.Equal(now.Add(3*time.Hour)) {
				t.Errorf("first window = %+v", five)
			}
			if week.Kind != model.WindowWeekly || week.Used != 5 || !week.ResetsAt.IsZero() {
				t.Errorf("second window = %+v", week)
			}
		})
	}
}

func TestLimitsWithoutClaude(t *testing.T) {
	p := New("")
	p.tools = limitTools{
		config: filepath.Join(t.TempDir(), ".claude.json"),
		find:   func() (string, error) { return "", fmt.Errorf("claude: %w", provider.ErrNoTool) },
		run: func(context.Context, string, ...string) ([]byte, error) {
			t.Error("ran a tool that is not there")
			return nil, nil
		},
	}
	if _, err := p.Limits(t.Context()); !errors.Is(err, provider.ErrNoTool) {
		t.Errorf("error = %v, want %v", err, provider.ErrNoTool)
	}
}
