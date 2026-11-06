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

func TestCalculateTotalAmount(t *testing.T) {
	testCases := []struct {
		name      string
		members   []string
		want      float64
		wantError bool
	}{
		{name: "Two valid members", members: []string{"1990_123", "10_124"}, want: 20.0},
		{name: "Three valid members", members: []string{"1233_1", "155_2", "2001_3"}, want: 33.89},
		{name: "Empty", members: []string{}},
		{name: "Non numeric amount", members: []string{"x_123"}, wantError: true},
		{name: "First valid, second non numeric", members: []string{"2000_1", "x_2"}, wantError: true},
		{name: "No float rounding error", members: []string{"10_a", "20_b"}, want: 0.3},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := calculateTotalAmount(testCase.members)

			if testCase.wantError && err == nil {
				t.Fatal("Expected error but didn't get one")
			}

			if !testCase.wantError && err != nil {
				t.Fatalf("Didn't expect error, got: %v", err)
			}

			if got != testCase.want {
				t.Errorf("Got %v, expected %v", got, testCase.want)
			}
		})
	}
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
