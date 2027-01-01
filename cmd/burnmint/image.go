package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/dogukanoklu/burnmint/internal/render/web"
)

// pngTimeout limits the time the browser may take for one card.
const pngTimeout = 30 * time.Second

// findBrowser returns the path of an installed Chromium-based browser.
func findBrowser() (string, error) {
	for _, name := range []string{
		"google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
		"microsoft-edge", "microsoft-edge-stable", "brave-browser", "chrome", "msedge",
	} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	var roots, apps []string
	switch runtime.GOOS {
	case "windows":
		roots = []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LocalAppData")}
		apps = []string{
			`Google\Chrome\Application\chrome.exe`,
			`Microsoft\Edge\Application\msedge.exe`,
			`Chromium\Application\chrome.exe`,
			`BraveSoftware\Brave-Browser\Application\brave.exe`,
		}
	case "darwin":
		roots = []string{"/Applications", filepath.Join(os.Getenv("HOME"), "Applications")}
		apps = []string{
			"Google Chrome.app/Contents/MacOS/Google Chrome",
			"Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"Chromium.app/Contents/MacOS/Chromium",
			"Brave Browser.app/Contents/MacOS/Brave Browser",
		}
	}
	for _, app := range apps {
		for _, root := range roots {
			path := filepath.Join(root, app)
			if info, err := os.Stat(path); root != "" && err == nil && !info.IsDir() {
				return path, nil
			}
		}
	}
	return "", errors.New("drawing images needs Chrome, Edge, Chromium, or Brave, and none was found")
}

// maxBrowsers limits the browsers that run at the same time.
const maxBrowsers = 4

// browserFlags make a browser work in the background, on local files only.
var browserFlags = []string{
	"--headless", "--disable-gpu", "--no-first-run", "--no-default-browser-check", "--disable-extensions", "--disable-sync",
	"--disable-background-networking", "--disable-component-update", "--host-resolver-rules=MAP * ~NOTFOUND",
}

// pngEnd is the last chunk of every PNG file.
var pngEnd = []byte("\x00\x00\x00\x00IEND\xaeB`\x82")

// jpegQuality keeps text and flat colors free of visible artifacts.
const jpegQuality = 92

// drawing is a document to be drawn as an image. The extension of its name
// tells the browser the type of the document.
type drawing struct {
	name          string
	document      []byte
	width, height int
}

func cardDrawing(c web.Card) drawing {
	d := drawing{c.Name + ".svg", c.SVG, c.Width, c.Height}
	if c.Animated {
		d.document = c.Frame(0)
	}
	return d
}

func toJPEG(data []byte) ([]byte, error) {
	pixels, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode PNG: %w", err)
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, pixels, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, fmt.Errorf("encode JPEG: %w", err)
	}
	return b.Bytes(), nil
}

// drawPNGs converts drawings to PNG. The standard library cannot draw SVG, so
// a local browser does it, with temporary profiles and without network access.
func drawPNGs(ctx context.Context, browser string, drawings []drawing) ([][]byte, error) {
	temp, err := os.MkdirTemp("", "burnmint-png-")
	if err != nil {
		return nil, fmt.Errorf("create temporary directory: %w", err)
	}
	defer removeTemp(temp)
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	images := make([][]byte, len(drawings))
	next := make(chan int)
	var workers sync.WaitGroup
	for range min(maxBrowsers, runtime.NumCPU(), len(drawings)) {
		workers.Go(func() {
			for i := range next {
				data, err := renderPNG(ctx, browser, temp, drawings[i])
				if err != nil {
					cancel(fmt.Errorf("draw %s: %w", drawings[i].name, err)) // the first error wins
					continue
				}
				images[i] = data
			}
		})
	}
	for i := range drawings {
		next <- i
	}
	close(next)
	workers.Wait()
	if ctx.Err() != nil {
		return nil, context.Cause(ctx)
	}
	return images, nil
}

func renderPNG(ctx context.Context, browser, temp string, d drawing) ([]byte, error) {
	source := filepath.Join(temp, d.name)
	if err := os.WriteFile(source, d.document, 0o600); err != nil {
		return nil, err
	}
	target := source + ".png"
	path := filepath.ToSlash(source)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // Windows drive letter
	}
	address := url.URL{Scheme: "file", Path: path}

	ctx, cancel := context.WithTimeout(ctx, pngTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, browser, append(slices.Clone(browserFlags),
		"--hide-scrollbars", "--force-device-scale-factor=1",
		"--user-data-dir="+filepath.Join(temp, d.name+"-profile"),
		fmt.Sprintf("--window-size=%d,%d", d.width, d.height),
		"--screenshot="+target,
		address.String(),
	)...)
	cmd.WaitDelay = time.Second
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start browser: %w", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()

	// Some browsers take seconds to exit after they wrote the image, so stop
	// them once it is complete. They also log harmless errors, so the image
	// decides about success.
	var data []byte
	poll := time.NewTicker(50 * time.Millisecond)
	defer poll.Stop()
	for data == nil {
		select {
		case <-poll.C:
			if content, err := os.ReadFile(target); err == nil && bytes.HasSuffix(content, pngEnd) {
				data = content
				cancel()
				<-exited
			}
		case runErr := <-exited:
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			var err error
			if data, err = os.ReadFile(target); err != nil {
				return nil, fmt.Errorf("%s wrote no image: %w\n%s", filepath.Base(browser), errors.Join(runErr, err), bytes.TrimSpace(output.Bytes()))
			}
		}
	}
	size, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if size.Width != d.width || size.Height != d.height {
		return nil, fmt.Errorf("image is %dx%d, want %dx%d", size.Width, size.Height, d.width, d.height)
	}
	return data, nil
}

// removeTemp deletes dir. Browser processes may hold files for a moment after
// the main process exits.
func removeTemp(dir string) {
	for range 50 {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
