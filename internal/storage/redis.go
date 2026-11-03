package storage

import (
	"context"
	"strconv"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/redis/go-redis/v9"
)

type SharedMemory struct {
	rdb *redis.Client
}

func NewSharedMemory(client *redis.Client) *SharedMemory {
	return &SharedMemory{rdb: client}
}

func (sm *SharedMemory) Save(ctx context.Context, r payment.Record) error {
	processorKey := "payments:" + string(r.Processor)
	score := float64(r.RequestedAt.UnixMilli())
	value := strconv.FormatInt(r.AmountCents, 10) + "_" + r.CorrelationID

	return sm.rdb.ZAdd(ctx, processorKey, redis.Z{Score: score, Member: value}).Err()
}
