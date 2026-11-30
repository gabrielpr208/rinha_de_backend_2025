package worker

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/gabrielpr208/projeto-lp/internal/processor"
	"github.com/gabrielpr208/projeto-lp/internal/storage"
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

func (p *Pool) Enqueue(req payment.Request) bool {
	select {
	case p.queue <- req:
		return true
	default:
		return false
	}
}

func (p *Pool) Start(ctx context.Context, n int) {
	for range n {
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
		RequestedAt:   time.Now().UTC().Truncate(time.Millisecond),
	}

	for _, c := range []*processor.Client{p.def, p.fallback} {
		err := c.Pay(ctx, pr)
		switch {
		case err == nil, errors.Is(err, processor.ErrDuplicate):
			// Duplicado = esse processor já tem o pagamento (tentativa anterior
			// deu timeout mas foi processada). Registrar mantém o summary consistente;
			// o Save é idempotente, então não conta em dobro se já estava salvo.
			p.save(ctx, pr, c.Name)
			return
		case errors.Is(err, processor.ErrRejected):
			log.Printf("pagamento %s descartado: %v", req.CorrelationID, err)
			return
		}
		// ErrUnavailable (5xx, rede, timeout): tenta o próximo processor.
	}

	time.Sleep(50 * time.Millisecond) // TODO: backoff de verdade
	if !p.Enqueue(req) {
		log.Printf("fila cheia, pagamento %s descartado", req.CorrelationID)
	}
}

func (p *Pool) save(ctx context.Context, pr payment.ProcessorRequest, name payment.Processor) {
	rec := payment.Record{
		CorrelationID: pr.CorrelationID,
		AmountCents:   payment.ToCents(pr.Amount),
		Processor:     name,
		RequestedAt:   pr.RequestedAt,
	}
	if err := p.store.Save(ctx, rec); err != nil {
		log.Printf("erro salvando pagamento %s: %v", rec.CorrelationID, err)
	}
}
