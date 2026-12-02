package healthcheck

import (
	"context"
	"encoding/json"
	"log"
	"sync/atomic"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/redis/go-redis/v9"
)

type Snapshot struct {
	Default  *Status
	Fallback *Status
}

type Monitor struct {
	rdb     *redis.Client
	current atomic.Pointer[Snapshot]
}

func NewMonitor(rdb *redis.Client) *Monitor {
	return &Monitor{rdb: rdb}
}

func (m *Monitor) Current() *Snapshot {
	return m.current.Load()
}

func (m *Monitor) Refresh(ctx context.Context) error {
	keyDefault := getStatusKey(payment.Default)
	keyFallback := getStatusKey(payment.Fallback)

	raw, err := m.rdb.MGet(ctx, keyDefault, keyFallback).Result()

	if err != nil {
		return err
	}

	resultDefault := decodeStatus(raw[0])
	resultFallback := decodeStatus(raw[1])

	m.current.Store(&Snapshot{
		Default:  resultDefault,
		Fallback: resultFallback,
	})

	return nil
}

func (m *Monitor) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				err := m.Refresh(ctx)
				if err != nil {
					log.Printf("healthcheck monitor: %v", err)
				}
			}
		}
	}()
}

func getStatusKey(name payment.Processor) string {
	return "health:status:" + string(name)
}

func decodeStatus(value any) *Status {
	result, ok := value.(string)

	if !ok {
		return nil
	}

	var status Status

	err := json.Unmarshal([]byte(result), &status)

	if err != nil {
		return nil
	}

	return &status
}
