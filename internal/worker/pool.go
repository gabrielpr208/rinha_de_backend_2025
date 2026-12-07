package worker

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/healthcheck"
	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/gabrielpr208/projeto-lp/internal/processor"
	"github.com/gabrielpr208/projeto-lp/internal/storage"
)

type health interface {
	Current() *healthcheck.Snapshot
}

type Pool struct {
	queue    chan payment.Request
	def      *processor.Client
	fallback *processor.Client
	store    storage.Store
	monitor  health
}

func NewPool(queueSize int, def, fallback *processor.Client, store storage.Store, monitor health) *Pool {
	return &Pool{
		queue:    make(chan payment.Request, queueSize),
		def:      def,
		fallback: fallback,
		store:    store,
		monitor:  monitor,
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

func (p *Pool) process(ctx context.Context, req payment.Request) {
	pr := payment.ProcessorRequest{
		CorrelationID: req.CorrelationID,
		Amount:        req.Amount,
		RequestedAt:   time.Now().UTC().Truncate(time.Millisecond),
	}

	order := healthcheck.Order(p.monitor.Current(), time.Now())

	for _, name := range order {
		c := p.client(name)
		err := c.Pay(ctx, pr)
		switch {
		case err == nil, errors.Is(err, processor.ErrDuplicate):
			p.save(ctx, pr, c.Name)
			return
		case errors.Is(err, processor.ErrRejected):
			log.Printf("pagamento %s descartado: %v", req.CorrelationID, err)
			return
		}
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

func (p *Pool) client(name payment.Processor) *processor.Client {
	if name == payment.Fallback {
		return p.fallback
	}
	return p.def
}
