package storage

import (
	"context"
	"sync"
	"time"

	"github.com/gabrielpr208/Projeto-LP/internal/payment"
)

// Memory é uma implementação em memória, boa para desenvolver e testar.
//
// ATENÇÃO: ela NÃO serve para a versão final. Com duas instâncias da API
// atrás do nginx, cada uma teria seus próprios dados e o /payments-summary
// sairia inconsistente. Implementem um Store compartilhado (ex.: redis.go).
type Memory struct {
	mu      sync.RWMutex
	records []payment.Record
}

func NewMemory() *Memory {
	return &Memory{}
}

func (m *Memory) Save(_ context.Context, r payment.Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records = append(m.records, r)
	return nil
}

func (m *Memory) Summary(_ context.Context, from, to *time.Time) (payment.Summary, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var cents [2]int64
	var counts [2]int64
	for _, r := range m.records {
		if from != nil && r.RequestedAt.Before(*from) {
			continue
		}
		if to != nil && r.RequestedAt.After(*to) {
			continue
		}
		i := 0
		if r.Processor == payment.Fallback {
			i = 1
		}
		counts[i]++
		cents[i] += r.AmountCents
	}

	return payment.Summary{
		Default:  payment.Totals{TotalRequests: counts[0], TotalAmount: float64(cents[0]) / 100},
		Fallback: payment.Totals{TotalRequests: counts[1], TotalAmount: float64(cents[1]) / 100},
	}, nil
}

func (m *Memory) Purge(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records = nil
	return nil
}
