package healthcheck

import (
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
)

const staleTimeout = 12 * time.Second

func Order(snapshot *Snapshot, now time.Time) []payment.Processor {
	if snapshot == nil {
		return []payment.Processor{payment.Default, payment.Fallback}
	}

	defaultFailing := isFailing(snapshot.Default, now)
	fallbackFailing := isFailing(snapshot.Fallback, now)

	if defaultFailing && fallbackFailing {
		return nil
	}

	if defaultFailing {
		return []payment.Processor{payment.Fallback, payment.Default}
	}

	return []payment.Processor{payment.Default, payment.Fallback}
}

func isFailing(status *Status, now time.Time) bool {
	if status == nil {
		return false
	}

	if now.Sub(time.UnixMilli(status.CheckedAt)) > staleTimeout {
		return false
	}

	return status.Failing
}
