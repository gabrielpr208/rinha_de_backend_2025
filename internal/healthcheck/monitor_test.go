package healthcheck

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/gabrielpr208/projeto-lp/internal/processor"
)

func TestRefresh(t *testing.T) {
	oldSnapshot := &Snapshot{
		Default: &Status{
			HealthStatus: processor.HealthStatus{Failing: false, MinResponseTime: 120},
			CheckedAt:    time.Now().Add(-30 * time.Second).UnixMilli(),
		},
		Fallback: &Status{
			HealthStatus: processor.HealthStatus{Failing: true, MinResponseTime: 220},
			CheckedAt:    time.Now().Add(-30 * time.Second).UnixMilli(),
		},
	}

	newSnapshot := &Snapshot{
		Default: &Status{
			HealthStatus: processor.HealthStatus{Failing: true, MinResponseTime: 220},
			CheckedAt:    time.Now().UnixMilli(),
		},
		Fallback: &Status{
			HealthStatus: processor.HealthStatus{Failing: false, MinResponseTime: 120},
			CheckedAt:    time.Now().UnixMilli(),
		},
	}

	t.Run("Refreshes default and fallback keeping the old snapshot", func(t *testing.T) {
		rdb, mr := newTestClients(t)
		monitor := NewMonitor(rdb)

		monitor.current.Store(oldSnapshot)

		setStatus(t, mr, payment.Default, *newSnapshot.Default)
		setStatus(t, mr, payment.Fallback, *newSnapshot.Fallback)

		err := monitor.Refresh(context.Background())

		if err != nil {
			t.Fatal(err)
		}

		got := monitor.Current()

		if got == oldSnapshot {
			t.Error("Refresh did not change the status")
		}

		if got.Default == nil || !got.Default.Failing || got.Default.MinResponseTime != 220 {
			t.Errorf("Wrong values in the new status(default): %+v", got)
		}

		if got.Fallback == nil || got.Fallback.Failing || got.Fallback.MinResponseTime != 120 {
			t.Errorf("Wrong values in the new status(fallback): %+v", got.Fallback)
		}

		if oldSnapshot.Default.Failing || !oldSnapshot.Fallback.Failing || oldSnapshot.Default.MinResponseTime != 120 || oldSnapshot.Fallback.MinResponseTime != 220 {
			t.Error("Refresh altered the old snapshot, but should not")
		}
	})

	t.Run("Non existent key returns nil", func(t *testing.T) {
		rdb, mr := newTestClients(t)
		monitor := NewMonitor(rdb)

		monitor.current.Store(oldSnapshot)

		setStatus(t, mr, payment.Default, *newSnapshot.Default)

		err := monitor.Refresh(context.Background())

		if err != nil {
			t.Fatal(err)
		}

		got := monitor.Current()

		if got.Fallback != nil {
			t.Error("Fallback status should be nil")
		}
	})

	t.Run("Invalid json", func(t *testing.T) {
		rdb, mr := newTestClients(t)
		monitor := NewMonitor(rdb)

		monitor.current.Store(oldSnapshot)

		err := mr.Set(getStatusKey(payment.Default), "invalid json")

		if err != nil {
			t.Fatal(err)
		}

		err = monitor.Refresh(context.Background())

		if err != nil {
			t.Fatal(err)
		}

		if monitor.Current().Default != nil {
			t.Error("Default should be nil with invalid json")
		}
	})

	t.Run("Redis down", func(t *testing.T) {
		rdb, mr := newTestClients(t)
		monitor := NewMonitor(rdb)

		monitor.current.Store(oldSnapshot)

		setStatus(t, mr, payment.Default, *newSnapshot.Default)
		setStatus(t, mr, payment.Fallback, *newSnapshot.Fallback)

		mr.Close()

		err := monitor.Refresh(context.Background())

		if err == nil {
			t.Error("Expected error, but got nil")
		}

		if monitor.Current() != oldSnapshot {
			t.Error("Snapshot should have been kept after Redis error")
		}
	})
}

func setStatus(t *testing.T, mr *miniredis.Miniredis, name payment.Processor, status Status) {
	t.Helper()

	data, err := json.Marshal(status)

	if err != nil {
		t.Fatal(err)
	}

	err = mr.Set(getStatusKey(name), string(data))

	if err != nil {
		t.Fatal(err)
	}
}
