package storage

import (
	"context"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
)

type Store interface {
	Save(ctx context.Context, r payment.Record) error
	Summary(ctx context.Context, from, to *time.Time) (payment.Summary, error)
	Purge(ctx context.Context) error
}
