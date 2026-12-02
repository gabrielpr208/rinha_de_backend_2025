package healthcheck

import (
	"context"
	"encoding/json"
	"fmt"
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
	t.Run("Lock winner saves healthcheck correctly", func(t *testing.T) {
		rdb, mr := newTestClients(t)
		client, calls := newFakeProcessor(t, http.StatusOK, `{"failing":true,"minResponseTime":120}`)
		checker := NewChecker(rdb, "api1", client)
		key := getStatusKey(payment.Default)

		err := checker.SaveHealthCheck(context.Background(), client)

		if err != nil {
			t.Fatal(err)
		}

		if calls.Load() != 1 {
			t.Fatalf("Expected 1 call, got %v", calls.Load())
		}

		result, err := mr.Get(key)

		if err != nil {
			t.Fatal(err)
		}

		var got Status

		err = json.Unmarshal([]byte(result), &got)

		if err != nil {
			t.Fatal(err)
		}

		if !got.Failing || got.MinResponseTime != 120 || got.CheckedAt == 0 {
			t.Errorf("Status record is inconsistent: %+v", got)
		}

		ttl := mr.TTL(key)

		if ttl != statusTTL {
			t.Errorf("Expected ttl: %v; Got: %v", statusTTL, ttl)
		}
	})

	t.Run("Lock loser does not call processor until ttl expires", func(t *testing.T) {
		rdb, mr := newTestClients(t)
		client, calls := newFakeProcessor(t, http.StatusOK, `{"failing":true,"minResponseTime":120}`)
		checker1 := NewChecker(rdb, "api1", client)
		checker2 := NewChecker(rdb, "api2", client)
		ctx := context.Background()

		err := checker1.SaveHealthCheck(ctx, client)

		if err != nil {
			t.Fatal(err)
		}

		err = checker2.SaveHealthCheck(ctx, client)

		if err != nil {
			t.Fatal(err)
		}

		if calls.Load() != 1 {
			t.Errorf("Expected 1 call, got %v", calls.Load())
		}

		mr.FastForward(6 * time.Second)

		err = checker2.SaveHealthCheck(ctx, client)

		if err != nil {
			t.Fatal(err)
		}

		if calls.Load() != 2 {
			t.Errorf("Expected 2 calls, got %v", calls.Load())
		}
	})

	for _, status := range []int{http.StatusTooManyRequests, http.StatusNotFound, http.StatusInternalServerError} {
		t.Run(fmt.Sprintf("Status %d does not record healthcheck", status), func(t *testing.T) {
			rdb, mr := newTestClients(t)
			client, _ := newFakeProcessor(t, status, "")
			checker := NewChecker(rdb, "api1", client)

			err := checker.SaveHealthCheck(context.Background(), client)

			if err == nil {
				t.Error("Expected error, got nil")
			}

			if mr.Exists(getStatusKey(payment.Default)) {
				t.Error("Healthcheck should not have been recorded, but did")
			}
		})
	}

	t.Run("Error does not change the last healthcheck", func(t *testing.T) {
		rdb, mr := newTestClients(t)
		client, _ := newFakeProcessor(t, http.StatusInternalServerError, "")
		checker := NewChecker(rdb, "api1", client)
		testValue := "test value"
		key := getStatusKey(payment.Default)

		err := mr.Set(key, testValue)

		if err != nil {
			t.Fatal(err)
		}

		err = checker.SaveHealthCheck(context.Background(), client)

		if err == nil {
			t.Error("Expected error, got nil")
		}

		value, err := mr.Get(key)

		if err != nil {
			t.Fatal(err)
		}

		if value != testValue {
			t.Errorf("Expected %s, got %s", testValue, value)
		}
	})
}

func newFakeProcessor(t *testing.T, status int, body string) (*processor.Client, *atomic.Int32) {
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
