// Package worker processa os pagamentos de forma assíncrona: o handler HTTP
// só enfileira e responde rápido; goroutines consomem a fila e falam com os processors.
package worker

import (
	"context"
	"log"
	"time"

	"github.com/gabrielpr208/Projeto-LP/internal/payment"
	"github.com/gabrielpr208/Projeto-LP/internal/processor"
	"github.com/gabrielpr208/Projeto-LP/internal/storage"
)

type Pool struct {
	queue    chan payment.Request
	def      *processor.Client
	fallback *processor.Client
	store    storage.Store
}

func NewPool(queueSize int, def, fallback *processor.Client, store storage.Store) *Pool {
	return &Pool{
		queue:    make(chan payment.Request, queueSize),
		def:      def,
		fallback: fallback,
		store:    store,
	}
}

// Enqueue tenta colocar o pagamento na fila sem bloquear.
// Retorna false se a fila estiver cheia.
func (p *Pool) Enqueue(req payment.Request) bool {
	select {
	case p.queue <- req:
		return true
	default:
		return false
	}
}

// Start sobe n goroutines consumindo a fila até o ctx ser cancelado.
func (p *Pool) Start(ctx context.Context, n int) {
	for i := 0; i < n; i++ {
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case req := <-p.queue:
					p.process(ctx, req)
				}
			}
		}()
	}
}

// process é o coração da estratégia — e o principal ponto a melhorar.
//
// Estratégia ingênua atual: tenta o default; se falhar, tenta o fallback;
// se os dois falharem, devolve pra fila.
//
// TODO (grupo):
//   - usar o health-check para escolher o processor antes de tentar;
//   - backoff antes de reenfileirar, para não martelar um processor caído;
//   - às vezes vale ESPERAR o default voltar em vez de pagar a taxa do fallback.
func (p *Pool) process(ctx context.Context, req payment.Request) {
	pr := payment.ProcessorRequest{
		CorrelationID: req.CorrelationID,
		Amount:        req.Amount,
		RequestedAt:   time.Now().UTC(),
	}

	for _, c := range []*processor.Client{p.def, p.fallback} {
		if err := c.Pay(ctx, pr); err != nil {
			continue
		}
		rec := payment.Record{
			CorrelationID: pr.CorrelationID,
			AmountCents:   payment.ToCents(pr.Amount),
			Processor:     c.Name,
			RequestedAt:   pr.RequestedAt,
		}
		if err := p.store.Save(ctx, rec); err != nil {
			log.Printf("erro salvando pagamento %s: %v", rec.CorrelationID, err)
		}
		return
	}

	// Nenhum processor aceitou: tenta de novo mais tarde.
	time.Sleep(50 * time.Millisecond) // TODO: backoff de verdade
	if !p.Enqueue(req) {
		log.Printf("fila cheia, pagamento %s descartado", req.CorrelationID)
	}
}
