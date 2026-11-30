package healthcheck

import (
	"context"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/redis/go-redis/v9"
)

const lockTTL = 5200 * time.Millisecond

func tryLock(ctx context.Context, rdb *redis.Client, processor payment.Processor, api string) (bool, error) {
	return rdb.SetNX(ctx, "health:lock:"+string(processor), api, lockTTL).Result()
}
