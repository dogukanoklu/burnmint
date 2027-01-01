package live

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"burnmint/internal/analytics"
	"burnmint/internal/render/web"
)

// minPollGap spares the disk if several pages are open.
const minPollGap = 400 * time.Millisecond

// Server serves the report to browsers on this machine. It looks for changes
// only when a page asks, so it is idle while no page follows the logs.
type Server struct {
	listener net.Listener
	token    string // part of the address, so that other programs and websites cannot guess it
	interval time.Duration
	data     func([]analytics.SessionStats) web.Data

	mu     sync.Mutex // guards the store
	store  *Store
	polled time.Time
}

// Listen opens a free port of the loopback interface. Pages ask for changes at
// the given interval. Data prepares at least one session for rendering.
func Listen(store *Store, interval time.Duration, data func([]analytics.SessionStats) web.Data) (*Server, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("open local port: %w", err)
	}
	return &Server{listener: listener, token: rand.Text(), interval: interval, data: data, store: store}, nil
}

// URL returns the address of the report.
func (s *Server) URL() string { return fmt.Sprintf("http://%s/%s/", s.listener.Addr(), s.token) }

// Serve answers requests until ctx is canceled, which is not an error.
func (s *Server) Serve(ctx context.Context) error {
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
	mux.HandleFunc("GET /{token}/{$}", s.handle("text/html; charset=utf-8", s.page))
	mux.HandleFunc("GET /{token}/data", s.handle("application/json", s.changes))
	mux.HandleFunc("GET /{token}/cards", s.handle("application/json", s.cards))
	return mux
}

var errNoUsage = errors.New("no usage found for the selected filters")

// handle checks the request and answers with what render writes, or with "no
// content" if it writes nothing.
func (s *Server) handle(contentType string, render func(io.Writer, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The host differs if a website made its own name point to this machine.
		if r.Host != s.listener.Addr().String() || subtle.ConstantTimeCompare([]byte(r.PathValue("token")), []byte(s.token)) != 1 {
			http.NotFound(w, r)
			return
		}
		header := w.Header()
		header.Set("Cache-Control", "no-store")
		header.Set("Referrer-Policy", "no-referrer")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")

		var body bytes.Buffer // a slow client must not hold the lock
		err := s.render(&body, r, render)
		switch {
		case errors.Is(err, errNoUsage):
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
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
	live := &web.Live{Version: s.store.Version(), Interval: s.interval, Keys: make([]int, len(sessions))}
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

func (s *Server) cards(w io.Writer, _ *http.Request) error {
	d, sessions := s.current()
	if len(sessions) == 0 {
		return errNoUsage
	}
	return web.ReportCards(w, d)
}
