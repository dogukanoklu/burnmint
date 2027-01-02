package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
)

// Claude Code has no documented way to read its limits from outside. Its /usage
// command, which also runs without a terminal and calls no model, asks the
// server and saves the answer in its configuration file. That file is read.
// Both may change with any version of Claude Code.
//
// --strict-mcp-config keeps the MCP servers of the user from starting.
var usageArgs = []string{"-p", "/usage", "--output-format", "json", "--no-session-persistence", "--strict-mcp-config"}

// savedRecently is how old saved limits may be to count as new, if Claude Code
// did not save them again.
const savedRecently = 2 * time.Minute

var _ provider.Limiter = (*Provider)(nil)

// limitTools are what Limits needs of the system; zero values are the real ones.
type limitTools struct {
	find   func() (string, error)
	run    provider.Runner
	config string // path of the configuration file of Claude Code
	now    func() time.Time
}

// Limits implements provider.Limiter.
func (p *Provider) Limits(ctx context.Context) ([]model.LimitPool, error) {
	tools, err := p.tools.withDefaults()
	if err != nil {
		return nil, err
	}
	path, err := tools.find()
	if err != nil {
		return nil, err
	}
	before, _ := readSaved(tools.config) // a missing file shows below
	out, err := tools.run(ctx, path, usageArgs...)
	// An answer of a model must be noticed even if the command failed after it.
	if answered := checkAnswer(out); errors.Is(answered, provider.ErrBilled) {
		return nil, answered
	} else if err == nil {
		err = answered
	}

	saved, readErr := readSaved(tools.config)
	if errors.Is(readErr, fs.ErrNotExist) {
		readErr = nil
	}
	if readErr != nil {
		return nil, errors.Join(err, readErr)
	}
	pools := saved.pools()
	switch {
	case err != nil:
		return pools, err
	case len(pools) == 0:
		return nil, errors.New("claude saved no limits; they exist only for subscriptions")
	case saved.Cached.FetchedAt == before.Cached.FetchedAt && tools.now().Sub(pools[0].FetchedAt) > savedRecently:
		return pools, errors.New("claude saved no new limits; is there a connection?")
	}
	return pools, nil
}

func (t limitTools) withDefaults() (limitTools, error) {
	if t.run == nil {
		t.run = provider.Run
	}
	if t.now == nil {
		t.now = time.Now
	}
	if t.find != nil && t.config != "" {
		return t, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return t, fmt.Errorf("locate Claude Code: %w", err)
	}
	if t.config == "" {
		dir := os.Getenv("CLAUDE_CONFIG_DIR")
		if dir == "" {
			dir = home
		}
		t.config = filepath.Join(dir, ".claude.json")
	}
	if t.find == nil {
		t.find = func() (string, error) { return findClaude(home) }
	}
	return t, nil
}

// findClaude prefers the claude of PATH to the one that the extension of an
// editor brings along.
func findClaude(home string) (string, error) {
	binary := "claude"
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	var patterns []string
	for _, editor := range []string{".vscode*", ".cursor*", ".windsurf*"} {
		patterns = append(patterns, filepath.Join(home, editor, "extensions", "anthropic.claude-code-*", "resources", "native-binary", binary))
	}
	patterns = append(patterns, filepath.Join(home, ".local", "bin", binary))
	return provider.FindTool("claude", patterns...)
}

// checkAnswer rejects an answer that a model gave, as a version of Claude Code
// that does not know the command would.
func checkAnswer(out []byte) error {
	var answer struct {
		Turns   int     `json:"num_turns"`
		Cost    float64 `json:"total_cost_usd"`
		IsError bool    `json:"is_error"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return fmt.Errorf("read the answer of claude: %w", err)
	}
	if answer.Turns != 0 || answer.Cost != 0 {
		return provider.ErrBilled
	}
	if answer.IsError {
		return errors.New("claude could not show its usage; is it logged in?")
	}
	return nil
}

type savedWindow struct {
	Utilization *float64   `json:"utilization"`
	ResetsAt    *time.Time `json:"resets_at"`
}

// savedConfig holds what is read of the configuration file.
type savedConfig struct {
	Account struct {
		Plan string `json:"organizationType"`
	} `json:"oauthAccount"`
	Cached struct {
		FetchedAt   int64 `json:"fetchedAtMs"`
		Utilization struct {
			FiveHour *savedWindow `json:"five_hour"`
			SevenDay *savedWindow `json:"seven_day"`
			Opus     *savedWindow `json:"seven_day_opus"`
			Sonnet   *savedWindow `json:"seven_day_sonnet"`
		} `json:"utilization"`
	} `json:"cachedUsageUtilization"`
}

func readSaved(path string) (savedConfig, error) {
	var c savedConfig
	data, err := os.ReadFile(path)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("read the saved limits in %s: %w", path, err)
	}
	return c, nil
}

func (c savedConfig) pools() []model.LimitPool {
	if c.Cached.FetchedAt == 0 {
		return nil
	}
	pool := model.LimitPool{Plan: planName(c.Account.Plan), FetchedAt: time.UnixMilli(c.Cached.FetchedAt)}
	u := c.Cached.Utilization
	for _, w := range []struct {
		kind  model.WindowKind
		model string
		saved *savedWindow
	}{
		{model.WindowFiveHours, "", u.FiveHour},
		{model.WindowWeekly, "", u.SevenDay},
		{model.WindowWeekly, "Opus", u.Opus},
		{model.WindowWeekly, "Sonnet", u.Sonnet},
	} {
		if w.saved == nil || w.saved.Utilization == nil {
			continue
		}
		window := model.LimitWindow{Kind: w.kind, Model: w.model, Used: *w.saved.Utilization}
		if w.saved.ResetsAt != nil {
			window.ResetsAt = *w.saved.ResetsAt
		}
		pool.Windows = append(pool.Windows, window)
	}
	if len(pool.Windows) == 0 {
		return nil
	}
	return []model.LimitPool{pool}
}

// planName turns "claude_pro" into "Pro".
func planName(organization string) string {
	name, ok := strings.CutPrefix(organization, "claude_")
	if !ok || name == "" {
		return ""
	}
	return strings.ToUpper(name[:1]) + name[1:]
}
