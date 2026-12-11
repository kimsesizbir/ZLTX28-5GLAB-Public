package main

// x28serve serves a local directory over LAN HTTP so the ZLT X28 modem can fetch
// deployment files with wget.
// Usage: x28serve <dir> [bind=0.0.0.0:8099]
import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

const defaultBind = "0.0.0.0:8099"

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "usage: %s <dir> [bind=%s]\n", os.Args[0], defaultBind)
		os.Exit(1)
	}
	dir := os.Args[1]
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		log.Fatalf("x28serve: invalid directory %q: %v", dir, err)
	}

	bind := defaultBind
	if len(os.Args) > 2 && os.Args[2] != "" {
		bind = os.Args[2]
	}

	fs := http.FileServer(http.Dir(dir))
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		log.Printf("%s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)
		fs.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:              bind,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		log.Printf("x28serve: %s -> http://%s", dir, bind)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case err := <-errCh:
		if err != nil {
			log.Fatalf("x28serve: %v", err)
		}
	case <-ctx.Done():
		log.Printf("x28serve: shutting down...")
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutCtx); err != nil {
			log.Printf("x28serve: shutdown error: %v", err)
		}
	}
}
