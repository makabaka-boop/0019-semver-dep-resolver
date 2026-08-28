// Command server runs the component version registry and dependency
// resolution service.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"semver-dep-resolver/internal/config"
	"semver-dep-resolver/internal/httpapi"
	"semver-dep-resolver/internal/migrate"
	"semver-dep-resolver/internal/service"
	"semver-dep-resolver/internal/store"
	"semver-dep-resolver/internal/worker"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("server: %v", err)
	}
}

func run() error {
	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return err
	}
	if err := migrate.Up(ctx, pool); err != nil {
		return err
	}

	st := store.New(pool)
	svcs := service.NewServices(st)
	srv := httpapi.NewServer(svcs, st)

	// Background worker for periodic consistency scans.
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	w := worker.New(st, log.Default())
	go w.Run(workerCtx)

	httpServer := &http.Server{
		Addr:    cfg.Addr,
		Handler: srv.Handler(),
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("listening on %s", cfg.Addr)
		errCh <- httpServer.ListenAndServe()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Printf("received signal %v, shutting down", sig)
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-errCh:
		return err
	}
}
