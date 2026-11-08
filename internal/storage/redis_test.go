package storage

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/redis/go-redis/v9"
)

type summaryTestCase struct {
	name    string
	records []payment.Record
	from    *time.Time
	to      *time.Time
	want    payment.Summary
}

type purgeTestCase struct {
	name    string
	records []payment.Record
}

func newTestSharedMemory(t *testing.T) (*SharedMemory, *miniredis.Miniredis) {
	t.Helper()

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	return NewSharedMemory(rdb), mr
}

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

func TestSharedMemorySummary(t *testing.T) {
	testCases := getSummaryTestCases()

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			sm, _ := newTestSharedMemory(t)

			err := saveRecords(sm, testCase.records)

			if err != nil {
				t.Fatal(err)
			}

			got, err := sm.Summary(context.Background(), testCase.from, testCase.to)

			if err != nil {
				t.Fatal(err)
			}

			if got != testCase.want {
				t.Errorf("Summary is inconsistent. Got: %+v; Expected: %+v", got, testCase.want)
			}
		})
	}
}

func TestSharedMemoryPurge(t *testing.T) {
	testCases := getPurgeTestCases()

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			sm, mr := newTestSharedMemory(t)

			err := saveRecords(sm, testCase.records)

			if err != nil {
				t.Fatal(err)
			}

			err = sm.Purge(context.Background())

			if err != nil {
				t.Fatal(err)
			}

			if mr.Exists("payments:default") {
				t.Error("Key payments:default was not deleted after purge")
			}

			if mr.Exists("payments:fallback") {
				t.Error("Key payments:fallback was not deleted after purge")
			}
		})
	}
}

func TestSharedMemoryRedisError(t *testing.T) {
	ctx := context.Background()
	t.Run("Save", func(t *testing.T) {
		sm, mr := newTestSharedMemory(t)

		mr.SetError("Boom")

		err := sm.Save(ctx, payment.Record{CorrelationID: "1", AmountCents: 2000, Processor: payment.Default, RequestedAt: time.Date(2025, 11, 6, 10, 0, 0, 0, time.UTC)})

		if err == nil {
			t.Fatal("Expected error, but didn't get one")
		}
	})

	t.Run("Summary with Redis down", func(t *testing.T) {
		sm, mr := newTestSharedMemory(t)

		mr.SetError("Boom")

		_, err := sm.Summary(ctx, nil, nil)

		if err == nil {
			t.Fatal("Expected error, but didn't get one")
		}
	})

	t.Run("Summary with invalid fallback members", func(t *testing.T) {
		sm, mr := newTestSharedMemory(t)

		_, err := mr.ZAdd("payments:fallback", 1, "x_x")

		if err != nil {
			t.Fatal(err)
		}

		_, err = sm.Summary(ctx, nil, nil)

		if err == nil {
			t.Fatal("Expected error, but didn't get one")
		}
	})

	t.Run("Purge", func(t *testing.T) {
		sm, mr := newTestSharedMemory(t)

		mr.SetError("Boom")

		err := sm.Purge(ctx)

		if err == nil {
			t.Fatal("Expected error, but didn't get one")
		}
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
				t.Fatalf("Didn't expect error, got: %+v", err)
			}

			if got != testCase.want {
				t.Errorf("Got %v, expected %v", got, testCase.want)
			}
		})
	}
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

func saveRecords(sm *SharedMemory, records []payment.Record) error {
	for _, record := range records {
		err := sm.Save(context.Background(), record)

		if err != nil {
			return err
		}
	}

	return nil
}

func getSummaryTestCases() []summaryTestCase {
	standardRecords := []payment.Record{
		{CorrelationID: "1", AmountCents: 2000, Processor: payment.Default, RequestedAt: time.Date(2025, 11, 6, 10, 0, 0, 0, time.UTC)},
		{CorrelationID: "2", AmountCents: 1000, Processor: payment.Default, RequestedAt: time.Date(2025, 11, 7, 10, 0, 0, 0, time.UTC)},
		{CorrelationID: "3", AmountCents: 3000, Processor: payment.Default, RequestedAt: time.Date(2025, 11, 8, 10, 0, 0, 0, time.UTC)},
		{CorrelationID: "4", AmountCents: 200, Processor: payment.Fallback, RequestedAt: time.Date(2025, 11, 9, 10, 0, 0, 0, time.UTC)},
		{CorrelationID: "5", AmountCents: 100, Processor: payment.Fallback, RequestedAt: time.Date(2025, 11, 10, 10, 0, 0, 0, time.UTC)},
		{CorrelationID: "6", AmountCents: 300, Processor: payment.Fallback, RequestedAt: time.Date(2025, 11, 11, 10, 0, 0, 0, time.UTC)},
		{CorrelationID: "7", AmountCents: 400, Processor: payment.Fallback, RequestedAt: time.Date(2025, 11, 12, 10, 0, 0, 0, time.UTC)},
	}

	return []summaryTestCase{
		{
			name:    "All records inside window",
			records: standardRecords,
			from:    new(time.Date(2025, 11, 5, 10, 0, 0, 0, time.UTC)),
			to:      new(time.Date(2025, 11, 13, 10, 0, 0, 0, time.UTC)),
			want: payment.Summary{
				Default: payment.Totals{
					TotalRequests: 3,
					TotalAmount:   60.0,
				},
				Fallback: payment.Totals{
					TotalRequests: 4,
					TotalAmount:   10.0,
				},
			},
		},
		{
			name: "Empty",
		},
		{
			name:    "Some records inside window",
			records: standardRecords,
			from:    new(time.Date(2025, 11, 7, 12, 0, 0, 0, time.UTC)),
			to:      new(time.Date(2025, 11, 10, 12, 0, 0, 0, time.UTC)),
			want: payment.Summary{
				Default: payment.Totals{
					TotalRequests: 1,
					TotalAmount:   30.0,
				},
				Fallback: payment.Totals{
					TotalRequests: 2,
					TotalAmount:   3.0,
				},
			},
		},
		{
			name:    "From nil, to nil",
			records: standardRecords,
			want: payment.Summary{
				Default: payment.Totals{
					TotalRequests: 3,
					TotalAmount:   60.0,
				},
				Fallback: payment.Totals{
					TotalRequests: 4,
					TotalAmount:   10.0,
				},
			},
		},
		{
			name:    "Payments made exactly at the same time as from and to",
			records: standardRecords,
			from:    new(time.Date(2025, 11, 6, 10, 0, 0, 0, time.UTC)),
			to:      new(time.Date(2025, 11, 11, 10, 0, 0, 0, time.UTC)),
			want: payment.Summary{
				Default: payment.Totals{
					TotalRequests: 3,
					TotalAmount:   60.0,
				},
				Fallback: payment.Totals{
					TotalRequests: 3,
					TotalAmount:   6.0,
				},
			},
		},
		{
			name:    "Only from",
			records: standardRecords,
			from:    new(time.Date(2025, 11, 8, 8, 0, 0, 0, time.UTC)),
			want: payment.Summary{
				Default: payment.Totals{
					TotalRequests: 1,
					TotalAmount:   30.0,
				},
				Fallback: payment.Totals{
					TotalRequests: 4,
					TotalAmount:   10.0,
				},
			},
		},
		{
			name:    "Only to",
			records: standardRecords,
			to:      new(time.Date(2025, 11, 10, 12, 0, 0, 0, time.UTC)),
			want: payment.Summary{
				Default: payment.Totals{
					TotalRequests: 3,
					TotalAmount:   60.0,
				},
				Fallback: payment.Totals{
					TotalRequests: 2,
					TotalAmount:   3.0,
				},
			},
		},
	}
}

func getPurgeTestCases() []purgeTestCase {
	return []purgeTestCase{
		{
			name: "Records in both processors",
			records: []payment.Record{
				{CorrelationID: "1", AmountCents: 1000, Processor: payment.Default, RequestedAt: time.Date(2025, 11, 10, 8, 0, 0, 0, time.UTC)},
				{CorrelationID: "2", AmountCents: 2000, Processor: payment.Fallback, RequestedAt: time.Date(2025, 11, 10, 10, 0, 0, 0, time.UTC)},
			},
		},
		{
			name:    "Records only in default",
			records: []payment.Record{{CorrelationID: "1", AmountCents: 1000, Processor: payment.Default, RequestedAt: time.Date(2025, 11, 10, 8, 0, 0, 0, time.UTC)}},
		},
		{
			name:    "Records only in fallback",
			records: []payment.Record{{CorrelationID: "1", AmountCents: 1000, Processor: payment.Fallback, RequestedAt: time.Date(2025, 11, 10, 8, 0, 0, 0, time.UTC)}},
		},
		{
			name: "Both without records",
		},
	}
}
