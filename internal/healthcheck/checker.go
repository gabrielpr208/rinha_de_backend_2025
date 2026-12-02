package healthcheck

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/gabrielpr208/projeto-lp/internal/processor"
	"github.com/redis/go-redis/v9"
)

const (
	lockTTL   = 5500 * time.Millisecond
	statusTTL = 15 * time.Second
)

type Status struct {
	processor.HealthStatus
	CheckedAt int64 `json:"checkedAt"`
}

type Checker struct {
	rdb        *redis.Client
	instanceID string
	clients    []*processor.Client
}

func NewChecker(rdb *redis.Client, instanceID string, clients ...*processor.Client) *Checker {
	return &Checker{rdb: rdb, instanceID: instanceID, clients: clients}
}

func tryLock(ctx context.Context, rdb *redis.Client, name payment.Processor, instanceID string) (bool, error) {
	return rdb.SetNX(ctx, getLockKey(name), instanceID, lockTTL).Result()
}

func (c *Checker) SaveHealthCheck(ctx context.Context, client *processor.Client) error {
	won, err := tryLock(ctx, c.rdb, client.Name, c.instanceID)

	if err != nil || !won {
		return err
	}

	hs, err := client.Health(ctx)

	if err != nil {
		return err
	}

	data, err := json.Marshal(Status{
		HealthStatus: hs,
		CheckedAt:    time.Now().UnixMilli(),
	})

	if err != nil {
		return err
	}

	return c.rdb.Set(ctx, getStatusKey(client.Name), data, statusTTL).Err()
}

func (c *Checker) Start(ctx context.Context) {
	for _, client := range c.clients {
		go func() {
			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()

			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					err := c.SaveHealthCheck(ctx, client)
					if err != nil {
						log.Printf("healthcheck %s: %v", client.Name, err)
					}
				}
			}
		}()
	}
}

func getLockKey(name payment.Processor) string {
	return "health:lock:" + string(name)
}
