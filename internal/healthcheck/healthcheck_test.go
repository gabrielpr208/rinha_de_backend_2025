package healthcheck

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/redis/go-redis/v9"
)

func TestTryLock(t *testing.T) {
	ctx := context.Background()
	rdb, mr := newTestClients(t)

	won, err := tryLock(ctx, rdb, payment.Default, "api1")

	if err != nil {
		t.Fatal(err)
	}

	if !won {
		t.Error("api1 should have won the lock, but didn't")
	}

	won, err = tryLock(ctx, rdb, payment.Default, "api2")

	if err != nil {
		t.Fatal(err)
	}

	if won {
		t.Error("api2 shouldn't have won the lock, but did")
	}

	mr.FastForward(6 * time.Second)

	won, err = tryLock(ctx, rdb, payment.Default, "api2")

	if err != nil {
		t.Fatal(err)
	}

	if !won {
		t.Error("api2 should have won the lock after timeout, but didn't")
	}
}

func newTestClients(t *testing.T) (*redis.Client, *miniredis.Miniredis) {
	t.Helper()

	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})

	return rdb, mr
}
