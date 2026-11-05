package storage

import (
	"context"
	"strconv"
	"strings"
	"time"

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
	processorKey := createKeyName(r.Processor)
	score := float64(r.RequestedAt.UnixMilli())
	value := strconv.FormatInt(r.AmountCents, 10) + "_" + r.CorrelationID

	return sm.rdb.ZAdd(ctx, processorKey, redis.Z{Score: score, Member: value}).Err()
}

func (sm *SharedMemory) Summary(ctx context.Context, from, to *time.Time) (payment.Summary, error) {
	keyDefault := createKeyName(payment.Default)
	keyFallback := createKeyName(payment.Fallback)
	start, stop := resolveNil(from, to)
	summary := payment.Summary{}

	totalsDefault, errDefault := getTotals(ctx, sm, keyDefault, start, stop)

	if errDefault != nil {
		return summary, errDefault
	}

	totalsFallback, errFallback := getTotals(ctx, sm, keyFallback, start, stop)

	if errFallback != nil {
		return summary, errFallback
	}

	summary.Default = totalsDefault
	summary.Fallback = totalsFallback

	return summary, nil
}

func (sm *SharedMemory) Purge(ctx context.Context) error {
	keyDefault := createKeyName(payment.Default)
	keyFallback := createKeyName(payment.Fallback)
	return sm.rdb.Del(ctx, keyDefault, keyFallback).Err()
}

func createKeyName(processor payment.Processor) string {
	return "payments:" + string(processor)
}

func resolveNil(from, to *time.Time) (any, any) {
	var start any
	var stop any

	if from == nil {
		start = "-inf"
	} else {
		start = from.UnixMilli()
	}

	if to == nil {
		stop = "+inf"
	} else {
		stop = to.UnixMilli()
	}

	return start, stop
}

func zrangeResult(ctx context.Context, sm *SharedMemory, key string, start, stop any) ([]string, error) {
	summaryMembers, err := sm.rdb.ZRangeArgs(ctx, redis.ZRangeArgs{
		Key:     key,
		Start:   start,
		Stop:    stop,
		ByScore: true,
	}).Result()

	if err != nil {
		return nil, err
	}

	return summaryMembers, nil
}

func calculateTotalAmount(summaryString []string) (float64, error) {
	var totalAmountCents int64

	for i := 0; i < len(summaryString); i++ {
		amountCentsString, _, _ := strings.Cut(summaryString[i], "_")
		amountCents, err := strconv.ParseInt(amountCentsString, 10, 64)

		if err != nil {
			return 0.0, err
		}

		totalAmountCents += amountCents
	}

	totalAmount := float64(totalAmountCents) / 100
	return totalAmount, nil
}

func getTotals(ctx context.Context, sm *SharedMemory, key string, start, stop any) (payment.Totals, error) {
	totals := payment.Totals{}
	summaryMembers, err := zrangeResult(ctx, sm, key, start, stop)

	if err != nil {
		return totals, err
	}

	totalAmount, errAmount := calculateTotalAmount(summaryMembers)

	if errAmount != nil {
		return totals, errAmount
	}

	totals.TotalAmount = totalAmount
	totals.TotalRequests = int64(len(summaryMembers))

	return totals, nil
}
