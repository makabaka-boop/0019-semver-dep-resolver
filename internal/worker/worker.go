// Package worker runs background, periodic maintenance tasks for the service.
package worker

import (
	"context"
	"log"
	"time"

	"semver-dep-resolver/internal/store"
)

// Worker runs periodic consistency scans against the store.
type Worker struct {
	store    *store.Store
	interval time.Duration
	logger   *log.Logger
}

// New constructs a background worker with the default scan interval.
func New(s *store.Store, logger *log.Logger) *Worker {
	return &Worker{
		store:    s,
		interval: time.Minute,
		logger:   logger,
	}
}

// Run starts the periodic scan loop, performing an immediate scan and then
// scanning on every tick until the context is cancelled.
func (w *Worker) Run(ctx context.Context) {
	w.runOnce(ctx)
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.runOnce(ctx)
		}
	}
}

// runOnce executes a single consistency scan and logs any findings.
func (w *Worker) runOnce(ctx context.Context) {
	findings, err := w.store.ScanIntegrity(ctx)
	if err != nil {
		w.logger.Printf("consistency scan failed: %v", err)
		return
	}
	if len(findings) == 0 {
		return
	}
	for _, f := range findings {
		w.logger.Printf("integrity finding [%s]: %s", f.Kind, f.Message)
	}
}
