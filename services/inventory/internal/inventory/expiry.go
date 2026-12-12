package inventory

import (
	"context"
	"log/slog"
	"time"
)

type Expirer interface {
	ExpireDue(ctx context.Context, limit int) (int, error)
}

type ExpiryWorker struct {
	store    Expirer
	log      *slog.Logger
	interval time.Duration
	batch    int
}

func NewExpiryWorker(store Expirer, logger *slog.Logger, interval time.Duration, batch int) *ExpiryWorker {
	if logger == nil {
		logger = slog.Default()
	}
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if batch <= 0 {
		batch = 100
	}

	return &ExpiryWorker{store: store, log: logger, interval: interval, batch: batch}
}

func (w *ExpiryWorker) Run(ctx context.Context) {
	w.log.Info("expiry worker started", "interval", w.interval, "batch", w.batch)
	defer w.log.Info("expiry worker stopped")

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	w.sweep(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.sweep(ctx)
		}
	}
}

func (w *ExpiryWorker) sweep(ctx context.Context) {
	for ctx.Err() == nil {
		batchCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		n, err := w.store.ExpireDue(batchCtx, w.batch)
		cancel()
		if n > 0 {
			w.log.Info("reservations expired", "count", n)
		}
		if err != nil {
			if ctx.Err() == nil {
				w.log.Error("expire reservations failed", "err", err)
			}
			return
		}
		if n < w.batch {
			return
		}
	}
}
