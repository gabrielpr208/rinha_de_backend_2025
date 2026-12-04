package healthcheck

import (
	"slices"
	"testing"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/gabrielpr208/projeto-lp/internal/processor"
)

type orderTestCase struct {
	name     string
	snapshot *Snapshot
	want     []payment.Processor
}

func TestOrder(t *testing.T) {
	timeNow := time.Now()
	testCases := orderTestCases(timeNow)

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got := Order(testCase.snapshot, timeNow)

			if !slices.Equal(got, testCase.want) {
				t.Errorf("Expected %v, got %v", testCase.want, got)
			}
		})
	}
}

func orderTestCases(timeNow time.Time) []orderTestCase {
	return []orderTestCase{
		{
			name: "Nil snapshot",
			want: []payment.Processor{payment.Default, payment.Fallback},
		},
		{
			name: "Both failing",
			snapshot: &Snapshot{
				Default: &Status{
					HealthStatus: processor.HealthStatus{Failing: true, MinResponseTime: 100},
					CheckedAt:    timeNow.Add(-10 * time.Second).UnixMilli(),
				},
				Fallback: &Status{
					HealthStatus: processor.HealthStatus{Failing: true, MinResponseTime: 120},
					CheckedAt:    timeNow.Add(-10 * time.Second).UnixMilli(),
				},
			},
		},
		{
			name: "Only default failing",
			snapshot: &Snapshot{
				Default: &Status{
					HealthStatus: processor.HealthStatus{Failing: true, MinResponseTime: 100},
					CheckedAt:    timeNow.Add(-10 * time.Second).UnixMilli(),
				},
				Fallback: &Status{
					HealthStatus: processor.HealthStatus{Failing: false, MinResponseTime: 120},
					CheckedAt:    timeNow.Add(-10 * time.Second).UnixMilli(),
				},
			},
			want: []payment.Processor{payment.Fallback, payment.Default},
		},
		{
			name: "Both not failing",
			snapshot: &Snapshot{
				Default: &Status{
					HealthStatus: processor.HealthStatus{Failing: false, MinResponseTime: 100},
					CheckedAt:    timeNow.Add(-10 * time.Second).UnixMilli(),
				},
				Fallback: &Status{
					HealthStatus: processor.HealthStatus{Failing: false, MinResponseTime: 120},
					CheckedAt:    timeNow.Add(-10 * time.Second).UnixMilli(),
				},
			},
			want: []payment.Processor{payment.Default, payment.Fallback},
		},
		{
			name: "Default failing fallback nil",
			snapshot: &Snapshot{
				Default: &Status{
					HealthStatus: processor.HealthStatus{Failing: true, MinResponseTime: 100},
					CheckedAt:    timeNow.Add(-10 * time.Second).UnixMilli(),
				},
			},
			want: []payment.Processor{payment.Fallback, payment.Default},
		},
		{
			name: "Old default failing",
			snapshot: &Snapshot{
				Default: &Status{
					HealthStatus: processor.HealthStatus{Failing: true, MinResponseTime: 100},
					CheckedAt:    timeNow.Add(-15 * time.Second).UnixMilli(),
				},
				Fallback: &Status{
					HealthStatus: processor.HealthStatus{Failing: false, MinResponseTime: 120},
					CheckedAt:    timeNow.Add(-10 * time.Second).UnixMilli(),
				},
			},
			want: []payment.Processor{payment.Default, payment.Fallback},
		},
	}
}
