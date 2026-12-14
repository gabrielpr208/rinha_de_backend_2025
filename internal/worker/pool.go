package worker

import (
	"context"
	"errors"
	"log"
	"math/rand/v2"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/healthcheck"
	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/gabrielpr208/projeto-lp/internal/processor"
	"github.com/gabrielpr208/projeto-lp/internal/storage"
)

const (
	baseDuration = 10 * time.Millisecond
	maxDuration  = 1 * time.Second
)

type health interface {
	Current() *healthcheck.Snapshot
}

type queueItem struct {
	CorrelationID    string
	Amount           float64
	RequestedAt      time.Time
	Attempts         int
	TimeoutProcessor payment.Processor
}

type Pool struct {
	queue     chan queueItem
	def       *processor.Client
	fallback  *processor.Client
	store     storage.Store
	monitor   health
	execAfter func(time.Duration, func())
}

func NewPool(queueSize int, def, fallback *processor.Client, store storage.Store, monitor health) *Pool {
	return &Pool{
		queue:    make(chan queueItem, queueSize),
		def:      def,
		fallback: fallback,
		store:    store,
		monitor:  monitor,
		execAfter: func(delay time.Duration, f func()) {
			time.AfterFunc(delay, f)
		},
	}
}

func (p *Pool) Enqueue(req payment.Request) bool {
	item := queueItem{
		CorrelationID: req.CorrelationID,
		Amount:        req.Amount,
		Attempts:      0,
	}
	select {
	case p.queue <- item:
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

func (p *Pool) process(ctx context.Context, item queueItem) {
	order := p.getOrder(item)
	var requestedAt time.Time

	if item.TimeoutProcessor != "" {
		requestedAt = item.RequestedAt
	} else {
		requestedAt = time.Now().UTC().Truncate(time.Millisecond)
	}

	req := payment.ProcessorRequest{
		CorrelationID: item.CorrelationID,
		Amount:        item.Amount,
		RequestedAt:   requestedAt,
	}

	for _, name := range order {
		c := p.client(name)
		err := c.Pay(ctx, req)
		switch {
		case err == nil, errors.Is(err, processor.ErrDuplicate):
			p.save(ctx, req, c.Name)
			return
		case errors.Is(err, processor.ErrTimeout):
			item.TimeoutProcessor = name
			item.RequestedAt = req.RequestedAt
			p.retry(ctx, item)
			return
		case errors.Is(err, processor.ErrRejected):
			log.Printf("payment %s rejected: %v", req.CorrelationID, err)
			return
		}
	}

	p.retry(ctx, item)
}

func (p *Pool) save(ctx context.Context, pr payment.ProcessorRequest, name payment.Processor) {
	rec := payment.Record{
		CorrelationID: pr.CorrelationID,
		AmountCents:   payment.ToCents(pr.Amount),
		Processor:     name,
		RequestedAt:   pr.RequestedAt,
	}
	if err := p.store.Save(ctx, rec); err != nil {
		log.Printf("error saving payment %s: %v", rec.CorrelationID, err)
	}
}

func (p *Pool) client(name payment.Processor) *processor.Client {
	if name == payment.Fallback {
		return p.fallback
	}
	return p.def
}

func (p *Pool) getOrder(item queueItem) []payment.Processor {
	if item.TimeoutProcessor != "" {
		return []payment.Processor{item.TimeoutProcessor}
	} else {
		return healthcheck.Order(p.monitor.Current(), time.Now())
	}
}

func (p *Pool) retry(ctx context.Context, item queueItem) {
	delay := backoff(item.Attempts)
	item.Attempts++
	requeue := func() {
		select {
		case <-ctx.Done():
			return
		case p.queue <- item:
			return
		}
	}
	p.execAfter(delay, requeue)
}

func backoff(attempts int) time.Duration {
	duration := baseDuration
	for i := 0; i < attempts && duration < maxDuration; i++ {
		duration *= 2
	}
	duration = min(duration, maxDuration)
	return duration/2 + rand.N(duration/2+1)
}
