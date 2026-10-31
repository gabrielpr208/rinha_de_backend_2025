// Package storage guarda os pagamentos processados e calcula o summary.
package storage

import (
	"context"
	"time"

	"github.com/gabrielpr208/Projeto-LP/internal/payment"
)

// Store é a interface que o resto do código usa. Trocar a implementação
// (memória -> Redis/Postgres) não deve exigir mudar handlers nem workers.
//
// from e to são opcionais (nil = sem limite), igual à query string do desafio.
type Store interface {
	Save(ctx context.Context, r payment.Record) error
	Summary(ctx context.Context, from, to *time.Time) (payment.Summary, error)
	Purge(ctx context.Context) error
}
