package healthcheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/gabrielpr208/projeto-lp/internal/processor"
	"github.com/redis/go-redis/v9"
)

func TestTryLock(t *testing.T) {
	t.Run("Lock is acquired when no other lock exists", func(t *testing.T) {
		rdb, mr := newTestClients(t)

		assertTryLock(t, rdb, payment.Default, "api1", true)
		assertTryLock(t, rdb, payment.Default, "api2", false)
		mr.FastForward(6 * time.Second)
		assertTryLock(t, rdb, payment.Default, "api2", true)
	})

	t.Run("Lock does not block other processor", func(t *testing.T) {
		rdb, _ := newTestClients(t)

		assertTryLock(t, rdb, payment.Default, "api1", true)
		assertTryLock(t, rdb, payment.Fallback, "api2", true)
	})
}

func TestSaveHealthCheck(t *testing.T) {

}

func NewFakeProcessor(t *testing.T, status int, body string) (*processor.Client, *atomic.Int32) {
	t.Helper()

	var calls atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.URL.Path != "/payments/service-health" {
			t.Errorf("Unexpected path: %s", r.URL.Path)
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	return processor.NewClient(payment.Default, server.URL), &calls
}

func assertTryLock(t *testing.T, rdb *redis.Client, processor payment.Processor, api string, want bool) {
	t.Helper()

	won, err := tryLock(context.Background(), rdb, processor, api)

	if err != nil {
		t.Fatal(err)
	}

	if won != want {
		t.Errorf("tryLock(%s): expected %t, got %t", api, want, won)
	}
}

func newTestClients(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	return rdb, mr
}
