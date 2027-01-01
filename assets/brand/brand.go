// Package brand embeds the burnmint logo and persona badge artwork.
package brand

import (
	"embed"
	"fmt"

	"github.com/dogukanoklu/burnmint/internal/persona"
)

// SVG documents of the logo.
var (
	//go:embed logo-mark-v2.svg
	Mark string
	//go:embed logo-mark-v2-mono.svg
	MonoMark string
	//go:embed logo-wordmark-v2-animated.svg
	AnimatedWordmark string
)

//go:embed badges/*.svg
var badges embed.FS

var badgeFiles = map[persona.Badge]string{
	persona.CacheAlchemist:   "cache-alchemist",
	persona.ContextHoarder:   "context-hoarder",
	persona.MidnightCompiler: "midnight-compiler",
	persona.ToolMaestro:      "tool-maestro",
	persona.SprintBurner:     "sprint-burner",
}

// Badge returns the 64x64 SVG document of b.
func Badge(b persona.Badge) (string, error) {
	data, err := badges.ReadFile("badges/" + badgeFiles[b] + ".svg")
	if err != nil {
		return "", fmt.Errorf("load artwork of badge %q: %w", b, err)
	}
	return string(data), nil
}
