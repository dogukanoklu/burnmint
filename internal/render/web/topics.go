package web

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/pricing"
)

const (
	maxTopics      = 4  // topics on the mintmark cards, including "others"
	maxTopicLength = 20 // characters of a topic name
)

// topic is a project on the mintmark cards. The last topic may combine all
// projects that have no topic of their own.
type topic struct {
	Name string
	analytics.ProjectStats
	CostliestTurn  pricing.Estimate
	LongestSession int // in turns
}

// topics returns the projects with the most tokens, largest first, followed by
// the combined remainder if there are more than maxTopics.
func (d Data) topics() []topic {
	projects := analytics.Projects(d.Sessions, analytics.SortTokens)
	named := len(projects)
	if named > maxTopics {
		named = maxTopics - 1
	}
	var topics []topic
	used := make(map[string]int)
	for _, p := range projects[:named] {
		name := topicName(p.Project)
		if used[name]++; used[name] > 1 {
			name = fmt.Sprintf("%s (%d)", name, used[name])
		}
		topics = append(topics, newTopic(d.Locale.Isolate(name), d.sessionsOf(projects[len(topics)]), d.Prices))
	}
	if named < len(projects) {
		topics = append(topics, newTopic(d.Locale.Text.Cards.Others, d.sessionsOf(projects[named:]...), d.Prices))
	}
	return topics
}

func (d Data) sessionsOf(projects ...analytics.ProjectStats) []analytics.SessionStats {
	var sessions []analytics.SessionStats
	for _, s := range d.Sessions {
		if slices.ContainsFunc(projects, func(p analytics.ProjectStats) bool { return p.Project == s.Project }) {
			sessions = append(sessions, s)
		}
	}
	return sessions
}

func newTopic(name string, sessions []analytics.SessionStats, prices *pricing.Table) topic {
	t := topic{Name: name}
	for i, s := range sessions {
		sessions[i].Project = "" // combine all sessions into one group
		t.LongestSession = max(t.LongestSession, len(s.Turns))
		if top := analytics.RankTurns(s.Turns, prices, 1).ByCost; len(top) > 0 && top[0].Cost.Cost > t.CostliestTurn.Cost {
			t.CostliestTurn = top[0].Cost
		}
	}
	t.ProjectStats = analytics.Projects(sessions, analytics.SortTokens)[0]
	return t
}

// topicName derives a display name from a project path. It keeps only the last
// folder, because cards are meant to be shared: "/home/dev/my-app" is "MyApp".
// Home folders are named after their owner and become "~".
func topicName(project string) string {
	folders := strings.FieldsFunc(project, func(r rune) bool { return r == '/' || r == '\\' })
	if len(folders) == 0 {
		return "~"
	}
	if len(folders) > 1 {
		switch strings.ToLower(folders[len(folders)-2]) {
		case "home", "users":
			return "~"
		}
	}
	var b strings.Builder
	for _, word := range strings.FieldsFunc(folders[len(folders)-1], func(r rune) bool {
		return r == '-' || r == '_' || unicode.IsSpace(r) || !unicode.IsPrint(r)
	}) {
		first, size := utf8.DecodeRuneInString(word)
		b.WriteRune(unicode.ToUpper(first))
		b.WriteString(word[size:])
	}
	name := []rune(b.String())
	switch {
	case len(name) == 0:
		return "~"
	case len(name) > maxTopicLength:
		return string(name[:maxTopicLength-1]) + "…"
	default:
		return string(name)
	}
}
