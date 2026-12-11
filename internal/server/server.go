package server

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

const (
	defaultReadHeaderTimeout = 10 * time.Second
	defaultIdleTimeout       = 60 * time.Second
)

// Server manages one or more HTTP listeners serving the same handler with graceful shutdown.
type Server struct {
	addrs   []string
	handler http.Handler

	mu      sync.Mutex
	servers []*http.Server
}

// ParseAddrs splits a comma-separated listen address list (e.g. ":5000,:2017").
func ParseAddrs(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		a := strings.TrimSpace(part)
		if a != "" {
			out = append(out, a)
		}
	}
	return out
}

// New creates a multi-address HTTP server wrapped with panic recovery and gzip compression middleware.
func New(addrs []string, handler http.Handler) *Server {
	cleaned := make([]string, 0, len(addrs))
	for _, a := range addrs {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	return &Server{
		addrs:   cleaned,
		handler: recoverMiddleware(GzipMiddleware(handler)),
	}
}

// Handler returns the server's wrapped HTTP handler (including panic recovery).
func (s *Server) Handler() http.Handler {
	return s.handler
}

// ListenAndServe binds all configured addresses and serves until ctx is cancelled or a server fails.
func (s *Server) ListenAndServe(ctx context.Context) error {
	if len(s.addrs) == 0 {
		return errors.New("server: no listen addresses configured")
	}

	listeners := make([]net.Listener, 0, len(s.addrs))
	servers := make([]*http.Server, 0, len(s.addrs))

	for _, addr := range s.addrs {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			for _, open := range listeners {
				_ = open.Close()
			}
			return fmt.Errorf("listen %s: %w", addr, err)
		}
		listeners = append(listeners, ln)
		servers = append(servers, &http.Server{
			Addr:              addr,
			Handler:           s.handler,
			ReadHeaderTimeout: defaultReadHeaderTimeout,
			IdleTimeout:       defaultIdleTimeout,
		})
	}

	s.mu.Lock()
	s.servers = servers
	s.mu.Unlock()

	errCh := make(chan error, len(servers))
	var wg sync.WaitGroup
	for i := range servers {
		srv := servers[i]
		ln := listeners[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("serve %s: %w", srv.Addr, err)
			}
		}()
	}

	var runErr error
	select {
	case <-ctx.Done():
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.Shutdown(shutCtx)
	case err := <-errCh:
		runErr = err
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = s.Shutdown(shutCtx)
	}

	wg.Wait()
	return runErr
}

// Shutdown gracefully stops all active HTTP servers.
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	servers := append([]*http.Server(nil), s.servers...)
	s.mu.Unlock()

	var firstErr error
	for _, srv := range servers {
		if err := srv.Shutdown(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("http panic on %s %s: %v\n%s", r.Method, r.URL.Path, rec, debug.Stack())
				WriteJSONStatus(w, http.StatusInternalServerError, statusMsg{
					OK:  false,
					Msg: "internal server error",
				})
			}
		}()
		next.ServeHTTP(w, r)
	})
}
