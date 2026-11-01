package storage

import (
	"context"
	"testing"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
)

// Exemplo de teste em Go: arquivo *_test.go, função TestXxx(t *testing.T).
// Rode com: go test ./...
func TestMemorySummaryFiltersByTime(t *testing.T) {
	ctx := context.Background()
	m := NewMemory()
	base := time.Date(2025, 7, 15, 12, 0, 0, 0, time.UTC)

	_ = m.Save(ctx, payment.Record{AmountCents: payment.ToCents(19.90), Processor: payment.Default, RequestedAt: base})
	_ = m.Save(ctx, payment.Record{AmountCents: payment.ToCents(0.10), Processor: payment.Default, RequestedAt: base.Add(time.Minute)})
	_ = m.Save(ctx, payment.Record{AmountCents: payment.ToCents(5.00), Processor: payment.Fallback, RequestedAt: base.Add(2 * time.Minute)})

	all, _ := m.Summary(ctx, nil, nil)
	if all.Default.TotalRequests != 2 || all.Default.TotalAmount != 20.00 {
		t.Errorf("default inesperado: %+v", all.Default)
	}
	if all.Fallback.TotalRequests != 1 || all.Fallback.TotalAmount != 5.00 {
		t.Errorf("fallback inesperado: %+v", all.Fallback)
	}

	from := base.Add(30 * time.Second)
	to := base.Add(90 * time.Second)
	window, _ := m.Summary(ctx, &from, &to)
	if window.Default.TotalRequests != 1 || window.Fallback.TotalRequests != 0 {
		t.Errorf("filtro por período falhou: %+v", window)
	}
}
