package worker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/healthcheck"
	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/gabrielpr208/projeto-lp/internal/processor"
	"github.com/gabrielpr208/projeto-lp/internal/storage"
)

type fakeMonitor struct {
	snapshot *healthcheck.Snapshot
}

func (fm *fakeMonitor) Current() *healthcheck.Snapshot {
	return fm.snapshot
}

func fakeProcessor(t *testing.T, status int) (url string, calls *atomic.Int32) {
	t.Helper()
	calls = &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(status)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, calls
}

func TestProcessHandlesProcessorResponses(t *testing.T) {
	cases := []struct {
		name             string
		defaultStatus    int
		fallbackStatus   int
		wantDefault      int64
		wantFallback     int64
		wantFallbackCall bool
		wantRequeued     bool
	}{
		{"default 200", 200, 200, 1, 0, false, false},
		{"default 422 conta como default", 422, 200, 1, 0, false, false},
		{"default 400 descarta sem fallback", 400, 200, 0, 0, false, false},
		{"default 500, fallback 200", 500, 200, 0, 1, true, false},
		{"default 500, fallback 422 conta como fallback", 500, 422, 0, 1, true, false},
		{"default 500, fallback 400 descarta", 500, 400, 0, 0, true, false},
		{"default 500, fallback 500 reenfileira", 500, 500, 0, 0, true, true},
	}

	timeNow := time.Now().UTC().Truncate(time.Millisecond)

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			defURL, _ := fakeProcessor(t, tc.defaultStatus)
			fbURL, fbCalls := fakeProcessor(t, tc.fallbackStatus)
			store := storage.NewMemory()
			p := NewPool(10,
				processor.NewClient(payment.Default, defURL),
				processor.NewClient(payment.Fallback, fbURL),
				store,
				&fakeMonitor{},
			)

			p.execAfter = func(delay time.Duration, f func()) {
				f()
			}
			ctx := context.Background()
			p.process(ctx, queueItem{CorrelationID: "4a7901b8-7d26-4d9d-aa19-4dc1c7cf60b3", Amount: 19.90, RequestedAt: timeNow, Attempts: 0})

			s, err := store.Summary(ctx, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if s.Default.TotalRequests != tc.wantDefault {
				t.Errorf("default: esperava %d, veio %d", tc.wantDefault, s.Default.TotalRequests)
			}
			if s.Fallback.TotalRequests != tc.wantFallback {
				t.Errorf("fallback: esperava %d, veio %d", tc.wantFallback, s.Fallback.TotalRequests)
			}
			if called := fbCalls.Load() > 0; called != tc.wantFallbackCall {
				t.Errorf("fallback chamado: esperava %v, veio %v", tc.wantFallbackCall, called)
			}
			if requeued := len(p.queue) == 1; requeued != tc.wantRequeued {
				t.Errorf("reenfileirado: esperava %v, veio %v", tc.wantRequeued, requeued)
			}
		})
	}
}
