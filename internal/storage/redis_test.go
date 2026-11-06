package storage

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/redis/go-redis/v9"
)

func TestSharedMemorySave(t *testing.T) {
	t.Run("default", func(t *testing.T) {
		sm, mr := newTestSharedMemory(t)

		assertSave(t, sm, mr, payment.Default)
	})

	t.Run("fallback", func(t *testing.T) {
		sm, mr := newTestSharedMemory(t)

		assertSave(t, sm, mr, payment.Fallback)
	})

}

func newTestSharedMemory(t *testing.T) (*SharedMemory, *miniredis.Miniredis) {
	t.Helper()

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	return NewSharedMemory(rdb), mr
}

func assertSave(t *testing.T, sm *SharedMemory, mr *miniredis.Miniredis, processor payment.Processor) {
	t.Helper()

	at := time.Date(2025, 7, 15, 12, 0, 0, 0, time.UTC)

	err := sm.Save(context.Background(), payment.Record{
		CorrelationID: "123",
		AmountCents:   1990,
		Processor:     processor,
		RequestedAt:   at,
	})

	if err != nil {
		t.Fatal(err)
	}

	sortedSet, err := mr.SortedSet("payments:" + string(processor))

	if err != nil {
		t.Fatal(err)
	}

	score, ok := sortedSet["1990_123"]

	if !ok {
		t.Errorf("Member 1990_123 not found. Set: %v", sortedSet)
		return
	}

	want := float64(at.UnixMilli())

	if score != want {
		t.Errorf("got score %v, wanted %v", score, want)
	}
}
