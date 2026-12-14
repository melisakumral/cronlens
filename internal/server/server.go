// Package server hosts the cronlens dashboard: the embedded UI, a JSON
// API and a server-sent event stream, behind a token guard.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/melisakumral/cronlens/internal/crontab"
)

// TokenHeader carries the access token on API requests.
const TokenHeader = "X-Cronlens-Token" // #nosec G101 -- a header name, not a secret

// Config configures a Server.
type Config struct {
	Addr        string
	Token       string // generated when empty
	AllowRemote bool
	// Load reads the crontab. It is called at start and whenever the
	// watched file changes.
	Load     func() (*crontab.File, error)
	Watch    string        // file to poll for changes; empty disables
	Poll     time.Duration // poll interval (default 2s)
	Tick     time.Duration // clock event interval (default 15s)
	Location *time.Location
	Now      func() time.Time
	Logger   *slog.Logger
}

// Server is the dashboard server.
type Server struct {
	cfg Config

	mu      sync.RWMutex
	file    *crontab.File
	loadErr string
	version int
	subs    map[chan string]struct{}
}

// New validates the configuration and loads the crontab once.
func New(cfg Config) (*Server, error) {
	if cfg.Load == nil {
		return nil, errors.New("server: no crontab loader")
	}
	if err := CheckBind(cfg.Addr, cfg.AllowRemote); err != nil {
		return nil, err
	}
	if cfg.Token == "" {
		t, err := NewToken()
		if err != nil {
			return nil, err
		}
		cfg.Token = t
	}
	if cfg.Poll <= 0 {
		cfg.Poll = 2 * time.Second
	}
	if cfg.Tick <= 0 {
		cfg.Tick = 15 * time.Second
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	s := &Server{cfg: cfg, subs: map[chan string]struct{}{}}
	s.reload()
	return s, nil
}

// Token returns the access token.
func (s *Server) Token() string { return s.cfg.Token }

// NewToken returns a random 128-bit hex token.
func NewToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CheckBind refuses non-loopback listen addresses unless allowRemote is set.
func CheckBind(addr string, allowRemote bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", addr, err)
	}
	if allowRemote {
		return nil
	}
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("refusing to listen on %q: the dashboard binds to loopback only; pass -allow-remote to expose it", addr)
	}
	return nil
}

func (s *Server) reload() {
	f, err := s.cfg.Load()
	s.mu.Lock()
	s.version++
	if err != nil {
		s.loadErr = err.Error()
		if s.file == nil {
			s.file = &crontab.File{}
		}
	} else {
		s.file, s.loadErr = f, ""
	}
	v := s.version
	s.mu.Unlock()
	if err != nil {
		s.cfg.Logger.Warn("crontab load failed", "err", err)
	} else {
		s.cfg.Logger.Info("crontab loaded", "jobs", len(f.Jobs), "version", v)
	}
	s.broadcast(fmt.Sprintf("event: state\ndata: {\"version\":%d}\n\n", v))
}

func (s *Server) broadcast(msg string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ch := range s.subs {
		select {
		case ch <- msg:
		default: // a slow client misses an event and catches up on the next
		}
	}
}

func (s *Server) now() time.Time { return s.cfg.Now().In(s.cfg.Location) }

// State builds the current dashboard state.
func (s *Server) State() State {
	s.mu.RLock()
	f, errText, v := s.file, s.loadErr, s.version
	s.mu.RUnlock()
	st := BuildState(f, s.now())
	st.Version, st.Error = v, errText
	return st
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, err := fs.Sub(uiFS, "ui")
	if err != nil {
		panic(err) // the embedded tree is fixed at build time
	}
	mux.Handle("GET /", http.FileServer(http.FS(sub)))
	mux.Handle("GET /api/state", s.guard(http.HandlerFunc(s.handleState)))
	mux.Handle("GET /api/explain", s.guard(http.HandlerFunc(s.handleExplain)))
	mux.Handle("GET /api/events", s.guard(http.HandlerFunc(s.handleEvents)))
	return headers(mux)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// guard accepts the token from the header or, for EventSource which
// cannot set headers, from the token query parameter.
func (s *Server) guard(next http.Handler) http.Handler {
	want := []byte(s.cfg.Token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get(TokenHeader)
		if got == "" {
			got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		if got == "" {
			got = r.URL.Query().Get("token")
		}
		if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing or wrong token"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.State())
}

func (s *Server) handleExplain(w http.ResponseWriter, r *http.Request) {
	expr := strings.TrimSpace(r.URL.Query().Get("expr"))
	if expr == "" || len(expr) > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "expr must be 1-200 characters"})
		return
	}
	writeJSON(w, http.StatusOK, Explain(expr, s.now()))
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Connection", "keep-alive")
	ch := make(chan string, 4)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	v := s.version
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()
	_, _ = fmt.Fprintf(w, "retry: 3000\nevent: state\ndata: {\"version\":%d}\n\n", v)
	s.writeTick(w)
	fl.Flush()
	tick := time.NewTicker(s.cfg.Tick)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = fmt.Fprint(w, msg)
		case <-tick.C:
			s.writeTick(w)
		}
		fl.Flush()
	}
}

func (s *Server) writeTick(w http.ResponseWriter) {
	_, _ = fmt.Fprintf(w, "event: tick\ndata: {\"now\":%q}\n\n", s.now().Format(time.RFC3339))
}

// Watch polls the watched file and reloads when its size or modification
// time changes. It returns when ctx is done.
func (s *Server) Watch(ctx context.Context) {
	if s.cfg.Watch == "" {
		return
	}
	stamp := func() string {
		fi, err := os.Stat(s.cfg.Watch)
		if err != nil {
			return "missing"
		}
		return fmt.Sprint(fi.ModTime().UnixNano(), fi.Size())
	}
	last := stamp()
	t := time.NewTicker(s.cfg.Poll)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if cur := stamp(); cur != last {
				last = cur
				s.reload()
			}
		}
	}
}

// ListenAndServe serves until ctx is cancelled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	return s.Serve(ctx, ln)
}

// Serve serves on ln until ctx is cancelled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	go s.Watch(ctx)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
		return nil
	}
}
