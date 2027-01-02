package live

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/dogukanoklu/burnmint/internal/analytics"
	"github.com/dogukanoklu/burnmint/internal/limits"
	"github.com/dogukanoklu/burnmint/internal/render/web"
)

// minPollGap spares the disk if several pages are open.
const minPollGap = 400 * time.Millisecond

// Server serves the report to browsers on this machine. It looks for changes
// only when a page asks, so it is idle while no page follows the logs. The same
// holds for the usage limits.
type Server struct {
	listener net.Listener
	run      string // tells pages of an earlier server on the same port apart
	interval time.Duration
	data     func([]analytics.SessionStats) web.Data
	limits   *limits.Tracker // nil if the report shows no limits
	filtered bool            // the report lacks some of the logs
	running  context.Context // of Serve; ends requests for limits

	mu     sync.Mutex // guards the store
	store  *Store
	polled time.Time
}

// Listen opens the first of ports that is not in use, on the loopback interface
// only. Port 0 is any free port. Pages ask for changes at the given interval.
// Data prepares at least one session for rendering.
func Listen(store *Store, interval time.Duration, ports []int, data func([]analytics.SessionStats) web.Data) (*Server, error) {
	var problems []error
	for _, port := range ports {
		listener, err := listen(port)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		return &Server{listener: listener, run: rand.Text(), interval: interval, data: data, store: store}, nil
	}
	return nil, errors.Join(problems...)
}

func listen(port int) (net.Listener, error) {
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	if port != 0 {
		// Windows lets two programs share a port if one of them listens on all
		// interfaces, and would then take its local requests away.
		if conn, err := net.DialTimeout("tcp4", address, 100*time.Millisecond); err == nil {
			conn.Close()
			return nil, fmt.Errorf("port %d is in use", port)
		}
	}
	listener, err := net.Listen("tcp4", address)
	if err != nil {
		return nil, fmt.Errorf("port %d is in use or not allowed: %w", port, err)
	}
	return listener, nil
}

// FollowLimits makes the report also show the usage limits that tracker keeps.
// Filtered tells that the report lacks some of the logs, so that it cannot tell
// what used a limit. It must be called before Serve.
func (s *Server) FollowLimits(tracker *limits.Tracker, filtered bool) {
	s.limits, s.filtered = tracker, filtered
}

// Port returns the port that is open.
func (s *Server) Port() int { return s.listener.Addr().(*net.TCPAddr).Port }

// URL returns the address of the report.
func (s *Server) URL() string { return fmt.Sprintf("http://%s/", s.listener.Addr()) }

// Close frees the port. Serve does so as well.
func (s *Server) Close() error { return s.listener.Close() }

// Serve answers requests until ctx is canceled, which is not an error.
func (s *Server) Serve(ctx context.Context) error {
	running, cancel := context.WithCancel(ctx)
	s.running = running
	if s.limits != nil {
		defer s.limits.Wait() // no tool outlives the server
	}
	defer cancel()
	server := &http.Server{Handler: s.handler(), ReadHeaderTimeout: 5 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 16 << 10}
	stop := context.AfterFunc(ctx, func() { server.Close() })
	defer stop()
	if err := server.Serve(s.listener); !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve report: %w", err)
	}
	return nil
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.handle("text/html; charset=utf-8", s.page))
	mux.HandleFunc("GET /data", s.handle("application/json", s.changes))
	mux.HandleFunc("GET /cards", s.handle("application/json", s.cards))
	if s.limits != nil {
		mux.HandleFunc("GET /limits", s.handle("application/json", s.usageLimits))
	}
	return mux
}

var (
	errNoUsage  = errors.New("no usage found for the selected filters")
	errOtherRun = errors.New("the page belongs to an earlier server")
)

// handle checks the request and answers with what render writes, or with "no
// content" if it writes nothing.
func (s *Server) handle(contentType string, render func(io.Writer, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The host differs if a website made its own name point to this machine.
		if r.Host != s.listener.Addr().String() && r.Host != "localhost:"+strconv.Itoa(s.Port()) {
			http.NotFound(w, r)
			return
		}
		header := w.Header()
		header.Set("Cache-Control", "no-store")
		header.Set("Cross-Origin-Resource-Policy", "same-origin")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")

		var body bytes.Buffer // a slow client must not hold the lock
		err := s.render(&body, r, render)
		switch {
		case errors.Is(err, errNoUsage):
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		case errors.Is(err, errOtherRun):
			http.Error(w, err.Error(), http.StatusConflict)
		case err != nil:
			http.Error(w, err.Error(), http.StatusInternalServerError)
		case body.Len() == 0:
			w.WriteHeader(http.StatusNoContent)
		default:
			header.Set("Content-Type", contentType)
			_, _ = body.WriteTo(w) // the client may be gone
		}
	}
}

func (s *Server) render(w io.Writer, r *http.Request, render func(io.Writer, *http.Request) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.polled) >= minPollGap {
		if err := s.store.Poll(r.Context()); err != nil {
			return err
		}
		s.polled = time.Now()
	}
	return render(w, r)
}

// current returns the data of all sessions.
func (s *Server) current() (web.Data, []Session) {
	sessions := s.store.Sessions()
	stats := make([]analytics.SessionStats, len(sessions))
	live := &web.Live{
		Run: s.run, Version: s.store.Version(), Interval: s.interval, Limits: s.limits != nil,
		Keys: make([]int, len(sessions)),
	}
	for i, session := range sessions {
		stats[i], live.Keys[i] = session.SessionStats, session.Key
	}
	d := s.data(stats)
	d.Live = live
	return d, sessions
}

func (s *Server) page(w io.Writer, _ *http.Request) error {
	d, sessions := s.current()
	if len(sessions) == 0 {
		return errNoUsage
	}
	return web.ReportHTML(w, d)
}

// changes writes the sessions that changed after the version of the page.
func (s *Server) changes(w io.Writer, r *http.Request) error {
	if r.FormValue("run") != s.run {
		return errOtherRun
	}
	since, err := strconv.ParseInt(r.FormValue("since"), 10, 64)
	if err != nil {
		since = 0
	}
	if since == s.store.Version() {
		return nil
	}
	d, sessions := s.current()
	return web.ReportChanges(w, d, func(i int) bool { return sessions[i].Changed > since }, s.store.Removed(since))
}

// usageLimits starts to ask the tools that are due, and writes what is known.
func (s *Server) usageLimits(w io.Writer, r *http.Request) error {
	if r.FormValue("run") != s.run {
		return errOtherRun
	}
	// A tool that was used since it was last asked is asked again.
	active := make(map[string]time.Time)
	for _, session := range s.store.Sessions() {
		if session.LastActiveAt.After(active[session.Provider]) {
			active[session.Provider] = session.LastActiveAt
		}
	}
	s.limits.Refresh(s.running, active)
	reports, pending := s.limits.Reports()
	return web.LimitsJSON(w, reports, pending, s.filtered, time.Now(), time.Local)
}

func (s *Server) cards(w io.Writer, r *http.Request) error {
	if r.FormValue("run") != s.run {
		return errOtherRun
	}
	d, sessions := s.current()
	if len(sessions) == 0 {
		return errNoUsage
	}
	return web.ReportCards(w, d)
}
