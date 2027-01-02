package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/provider"
)

// The usage command of the Antigravity CLI, agy, answers without a model. It
// needs agy 1.5.22 or later, and a login with a Google account.
var usageArgs = []string{"usage", "--json"}

var _ provider.Limiter = (*Provider)(nil)

// limitTools are what Limits needs of the system; zero values are the real ones.
type limitTools struct {
	find func() (string, error)
	run  provider.Runner
	now  func() time.Time
}

// Limits implements provider.Limiter.
func (p *Provider) Limits(ctx context.Context) ([]model.LimitPool, error) {
	find, run, now := p.tools.find, p.tools.run, p.tools.now
	if find == nil {
		find = findAgy
	}
	if run == nil {
		run = provider.Run
	}
	if now == nil {
		now = time.Now
	}
	path, err := find()
	if err != nil {
		return nil, err
	}
	out, err := run(ctx, path, usageArgs...)
	pools, parseErr := parseUsage(out, now())
	// An answer of a model must be noticed even if the command failed after it.
	if err != nil && !errors.Is(parseErr, provider.ErrBilled) {
		return nil, err
	}
	return pools, parseErr
}

// findAgy looks where the installer and the extension of VS Code put agy.
func findAgy() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate agy: %w", err)
	}
	binary := "agy"
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	patterns := []string{filepath.Join(home, ".gemini", "bin", binary), filepath.Join(home, ".local", "bin", binary)}
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		patterns = append(patterns, filepath.Join(local, "agy", "bin", binary))
	}
	return provider.FindTool("agy", patterns...)
}

func parseUsage(out []byte, now time.Time) ([]model.LimitPool, error) {
	var answer struct {
		Status  string `json:"status"`
		Turns   int    `json:"num_turns"`
		Command struct {
			Name string `json:"name"`
			Data struct {
				Groups []struct {
					Name    string `json:"name"`
					Buckets []struct {
						ID        string   `json:"id"`
						Window    string   `json:"window"`
						Remaining *float64 `json:"remaining_fraction"`
						Amount    any      `json:"remaining_amount"`
						ResetTime string   `json:"reset_time"`
						Disabled  bool     `json:"disabled"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		return nil, fmt.Errorf("read the answer of agy: %w", err)
	}
	if answer.Turns != 0 {
		return nil, provider.ErrBilled
	}
	if answer.Status != "SUCCESS" || answer.Command.Name != "usage" {
		return nil, fmt.Errorf("agy could not show its usage (status %q); is it up to date and logged in?", answer.Status)
	}

	var pools []model.LimitPool
	for _, g := range answer.Command.Data.Groups {
		name := g.Name
		if n := len(name) - len(" models"); n > 0 && strings.EqualFold(name[n:], " models") {
			name = name[:n]
		}
		pool := model.LimitPool{Group: name, Models: modelPrefixes(name), FetchedAt: now}
		for _, b := range g.Buckets {
			if b.Disabled {
				continue
			}
			window := model.LimitWindow{Kind: windowKind(b.Window, b.ID)}
			if reset, err := time.Parse(time.RFC3339, b.ResetTime); err == nil && reset.Year() > 1970 {
				window.ResetsAt = reset // limits the account lacks are dated at the epoch
			}
			switch {
			case b.Remaining != nil:
				window.Used = min(max((1-*b.Remaining)*100, 0), 100)
			case b.Amount == nil && !window.ResetsAt.IsZero():
				window.Used = 100 // agy leaves out a fraction of zero
			default:
				continue
			}
			pool.Windows = append(pool.Windows, window)
		}
		if len(pool.Windows) > 0 {
			pools = append(pools, pool)
		}
	}
	if len(pools) == 0 {
		return nil, errors.New("agy reported no limits")
	}
	return pools, nil
}

// windowKind reads the length of a window from its name, or else from its ID,
// such as "gemini-weekly" or "gemini-5h".
func windowKind(window, id string) model.WindowKind {
	for _, s := range []string{strings.ToLower(window), strings.ToLower(id)} {
		switch {
		case strings.Contains(s, "week"):
			return model.WindowWeekly
		case strings.Contains(s, "5h") || strings.Contains(s, "five") || strings.Contains(s, "hour"):
			return model.WindowFiveHours
		case strings.Contains(s, "day") || strings.Contains(s, "daily"):
			return model.WindowDaily
		}
	}
	return model.WindowKind(window)
}

// modelPrefixes returns the names that the models of a group start with. Gemini
// models share one pool, and all other models another.
func modelPrefixes(group string) []string {
	if strings.Contains(strings.ToLower(group), "gemini") {
		return []string{"gemini"}
	}
	return []string{"claude", "gpt"}
}
