package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/model"
	"github.com/dogukanoklu/burnmint/internal/render/term"
	"github.com/dogukanoklu/burnmint/internal/render/web"
)

// Default output paths.
const (
	defaultCardDir = "burnmint-mintmark"
	defaultReport  = "burnmint-report.html"
)

// outputFile is a rendered file to be written to path.
type outputFile struct {
	path string
	data []byte
}

// writeMintmark writes the cards in all requested formats. The HTML format is a
// page that shows all cards.
func (a *app) writeMintmark(ctx context.Context, now time.Time) error {
	data, err := a.webData(now)
	if err != nil {
		return err
	}
	cards, err := web.MintmarkCards(data)
	if err != nil {
		return err
	}
	dir := cmp.Or(a.out, defaultCardDir)

	images := map[string][][]byte{} // by format, in the order of cards
	if a.wants(formatPNG) || a.wants(formatJPEG) || a.wants(formatGIF) {
		browser, err := findBrowser()
		switch {
		case err == nil:
			if a.progress {
				fmt.Fprintln(a.stderr, "Drawing images...")
			}
			if images, err = a.drawCards(ctx, browser, cards); err != nil {
				return err
			}
		case a.defaulted:
			fmt.Fprintf(a.stderr, "burnmint: %v; writing SVG files instead\n", err)
			a.formats = []string{formatSVG}
		default:
			return fmt.Errorf("%w; --format svg works without one", err)
		}
	}

	var files []outputFile
	var links []string // formats that the gallery can link to
	summary, target := "", dir
	for _, format := range a.formats {
		if format == formatHTML {
			continue
		}
		links = append(links, format)
		count := 0
		for i, c := range cards {
			content := c.SVG
			if format != formatSVG {
				content = images[format][i]
			}
			if content == nil {
				continue // only animated cards have a GIF
			}
			files = append(files, outputFile{filepath.Join(dir, c.Name+"."+format), content})
			count++
		}
		summary += fmt.Sprintf("Wrote %d cards as %s to %s\n", count, strings.ToUpper(format), dir)
	}
	if a.wants(formatHTML) {
		var page bytes.Buffer
		if err := web.MintmarkIndex(&page, data, cards, links); err != nil {
			return err
		}
		target = filepath.Join(dir, "index.html")
		files = append(files, outputFile{target, page.Bytes()})
		summary += fmt.Sprintf("Wrote gallery to %s\n", target)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create card directory: %w", err)
	}
	return a.writeFiles(files, summary, target)
}

// drawCards returns the requested images of the cards by format. A GIF is nil
// for cards without animation.
func (a *app) drawCards(ctx context.Context, browser string, cards []web.Card) (map[string][][]byte, error) {
	var drawings []drawing
	if a.wants(formatPNG) || a.wants(formatJPEG) {
		for _, c := range cards {
			drawings = append(drawings, cardDrawing(c))
		}
	}
	stills := len(drawings)
	sheets := map[int]web.Sheet{} // by card
	if a.wants(formatGIF) {
		for i, c := range cards {
			if !c.Animated {
				continue
			}
			sheet, err := c.Sheet(gifWidth, gifFrames)
			if err != nil {
				return nil, err
			}
			sheets[i] = sheet
			drawings = append(drawings, sheetDrawing(c.Name, sheet))
		}
	}
	drawn, err := drawPNGs(ctx, browser, drawings)
	if err != nil {
		return nil, err
	}

	images := map[string][][]byte{formatPNG: drawn[:stills]}
	if a.wants(formatJPEG) {
		for _, data := range drawn[:stills] {
			converted, err := toJPEG(data)
			if err != nil {
				return nil, err
			}
			images[formatJPEG] = append(images[formatJPEG], converted)
		}
	}
	if a.wants(formatGIF) {
		images[formatGIF] = make([][]byte, len(cards))
		next := stills
		for i := range cards {
			sheet, ok := sheets[i]
			if !ok {
				continue
			}
			if images[formatGIF][i], err = toGIF(drawn[next], sheet); err != nil {
				return nil, err
			}
			next++
		}
	}
	return images, nil
}

func (a *app) writeReport(now time.Time) error {
	data, err := a.webData(now)
	if err != nil {
		return err
	}
	var page bytes.Buffer
	if err := web.ReportHTML(&page, data); err != nil {
		return err
	}
	path := cmp.Or(a.out, defaultReport)
	return a.writeFiles([]outputFile{{path, page.Bytes()}}, fmt.Sprintf("Wrote report to %s\n", path), path)
}

// writeFiles writes all files, prints summary, and opens target if --open is
// set.
func (a *app) writeFiles(files []outputFile, summary, target string) error {
	for _, f := range files {
		if err := os.WriteFile(f.path, f.data, 0o644); err != nil {
			return fmt.Errorf("write output: %w", err)
		}
	}
	fmt.Fprint(a.stdout, summary)
	if a.open {
		return openFile(target)
	}
	return nil
}

func (a *app) webData(now time.Time) (web.Data, error) {
	parsed, err := a.sessions(time.Time{})
	if err != nil {
		return web.Data{}, err
	}
	home := homeDir() // names the user, and the files are made to be shared
	for i := range parsed {
		parsed[i].Project = term.ShortenHome(parsed[i].Project, home)
	}
	sessions := analytics.Sessions(parsed, a.prices, analytics.SortDate)
	if len(sessions) == 0 {
		return web.Data{}, errNoUsage
	}
	return a.pageData(sessions, now), nil
}

var errNoUsage = errors.New("no usage found for the selected filters")

// pageData prepares sessions, sorted by date, for the report and the cards.
func (a *app) pageData(sessions []analytics.SessionStats, now time.Time) web.Data {
	used := make([]model.Session, len(sessions))
	for i, s := range sessions {
		used[i] = s.Session
	}
	var titles []web.Provider // of the tools with usage
	for _, p := range a.providers {
		if slices.ContainsFunc(sessions, func(s analytics.SessionStats) bool { return s.Provider == p.Name() }) {
			titles = append(titles, web.Provider{Name: p.Name(), Title: p.Title()})
		}
	}
	return web.Data{
		Sessions:  sessions,
		Summary:   analytics.Summarize(sessions, a.prices, time.Local),
		Tools:     analytics.Tools(used),
		Prices:    a.prices,
		Providers: titles,
		Generated: now,
		Version:   shortVersion(programVersion()),
		Location:  time.Local,
		Locale:    a.locale,
		Theme:     a.theme,
	}
}

// openFile opens path in the default application.
func openFile(path string) error {
	path, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("open report: %w", err)
	}
	return openTarget(path)
}

// openTarget opens an absolute path or a URL in the default application.
func openTarget(path string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	case "darwin":
		cmd = exec.Command("open", path)
	default:
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("open report: %w", err)
	}
	return cmd.Process.Release()
}
