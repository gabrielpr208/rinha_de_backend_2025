package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/gabrielpr208/projeto-lp/internal/storage"
	"github.com/gabrielpr208/projeto-lp/internal/worker"
)

const validID = "4a7901b8-7d26-4d9d-aa19-4dc1c7cf60b3"

type failingStore struct{}

func (failingStore) Save(context.Context, payment.Record) error {
	return errors.New("store down")
}

func (failingStore) Summary(context.Context, *time.Time, *time.Time) (payment.Summary, error) {
	return payment.Summary{}, errors.New("store down")
}

func (failingStore) Purge(context.Context) error {
	return errors.New("store down")
}

func newTestRouter(queueSize int, store storage.Store) http.Handler {
	pool := worker.NewPool(queueSize, nil, nil, store, nil)
	return NewRouter(pool, store)
}

func do(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func iso(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

func TestCreatePayment(t *testing.T) {
	cases := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{"valid payment", `{"correlationId":"` + validID + `","amount":19.90}`, http.StatusAccepted},
		{"invalid json", `{"correlationId":`, http.StatusBadRequest},
		{"empty body", ``, http.StatusBadRequest},
		{"amount as string", `{"correlationId":"` + validID + `","amount":"19.90"}`, http.StatusBadRequest},
		{"missing correlationId", `{"amount":19.90}`, http.StatusUnprocessableEntity},
		{"malformed correlationId", `{"correlationId":"not-a-uuid","amount":19.90}`, http.StatusUnprocessableEntity},
		{"missing amount", `{"correlationId":"` + validID + `"}`, http.StatusUnprocessableEntity},
		{"zero amount", `{"correlationId":"` + validID + `","amount":0}`, http.StatusUnprocessableEntity},
		{"negative amount", `{"correlationId":"` + validID + `","amount":-1}`, http.StatusUnprocessableEntity},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestRouter(10, storage.NewMemory())
			rec := do(t, h, http.MethodPost, "/payments", tc.body)
			if rec.Code != tc.wantStatus {
				t.Errorf("expected status %d, got %d (body: %q)", tc.wantStatus, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestCreatePaymentQueueFull(t *testing.T) {
	h := newTestRouter(1, storage.NewMemory())
	body := `{"correlationId":"` + validID + `","amount":19.90}`

	if rec := do(t, h, http.MethodPost, "/payments", body); rec.Code != http.StatusAccepted {
		t.Fatalf("first payment: expected status %d, got %d", http.StatusAccepted, rec.Code)
	}

	if rec := do(t, h, http.MethodPost, "/payments", body); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("second payment: expected status %d, got %d", http.StatusServiceUnavailable, rec.Code)
	}
}

func TestSummary(t *testing.T) {
	ctx := context.Background()
	store := storage.NewMemory()
	base := time.Date(2025, 7, 15, 12, 0, 0, 0, time.UTC)

	_ = store.Save(ctx, payment.Record{CorrelationID: "a", AmountCents: payment.ToCents(19.90), Processor: payment.Default, RequestedAt: base})
	_ = store.Save(ctx, payment.Record{CorrelationID: "b", AmountCents: payment.ToCents(0.10), Processor: payment.Default, RequestedAt: base.Add(time.Minute)})
	_ = store.Save(ctx, payment.Record{CorrelationID: "c", AmountCents: payment.ToCents(5.00), Processor: payment.Fallback, RequestedAt: base.Add(2 * time.Minute)})

	h := newTestRouter(10, store)

	type totals map[string]float64
	cases := []struct {
		name  string
		query url.Values
		want  map[string]totals
	}{
		{
			name:  "no filters",
			query: url.Values{},
			want: map[string]totals{
				"default":  {"totalRequests": 2, "totalAmount": 20.00},
				"fallback": {"totalRequests": 1, "totalAmount": 5.00},
			},
		},
		{
			name:  "from and to",
			query: url.Values{"from": {iso(base.Add(30 * time.Second))}, "to": {iso(base.Add(90 * time.Second))}},
			want: map[string]totals{
				"default":  {"totalRequests": 1, "totalAmount": 0.10},
				"fallback": {"totalRequests": 0, "totalAmount": 0},
			},
		},
		{
			name:  "only from",
			query: url.Values{"from": {iso(base.Add(30 * time.Second))}},
			want: map[string]totals{
				"default":  {"totalRequests": 1, "totalAmount": 0.10},
				"fallback": {"totalRequests": 1, "totalAmount": 5.00},
			},
		},
		{
			name:  "only to",
			query: url.Values{"to": {iso(base.Add(30 * time.Second))}},
			want: map[string]totals{
				"default":  {"totalRequests": 1, "totalAmount": 19.90},
				"fallback": {"totalRequests": 0, "totalAmount": 0},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, http.MethodGet, "/payments-summary?"+tc.query.Encode(), "")
			if rec.Code != http.StatusOK {
				t.Fatalf("expected status %d, got %d (body: %q)", http.StatusOK, rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("expected Content-Type application/json, got %q", ct)
			}

			var got map[string]totals
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("invalid JSON %q: %v", rec.Body.String(), err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("expected %v, got %v", tc.want, got)
			}
		})
	}
}

func TestSummaryInvalidTime(t *testing.T) {
	cases := []struct {
		name  string
		query url.Values
	}{
		{"invalid from", url.Values{"from": {"yesterday"}}},
		{"invalid to", url.Values{"to": {"2025-13-01T00:00:00.000Z"}}},
		{"date without time", url.Values{"from": {"2025-07-15"}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestRouter(10, storage.NewMemory())
			rec := do(t, h, http.MethodGet, "/payments-summary?"+tc.query.Encode(), "")
			if rec.Code != http.StatusBadRequest {
				t.Errorf("expected status %d, got %d", http.StatusBadRequest, rec.Code)
			}
		})
	}
}

func TestSummaryStoreError(t *testing.T) {
	h := newTestRouter(10, failingStore{})
	rec := do(t, h, http.MethodGet, "/payments-summary", "")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d", http.StatusInternalServerError, rec.Code)
	}
}

func TestPurge(t *testing.T) {
	ctx := context.Background()
	store := storage.NewMemory()
	_ = store.Save(ctx, payment.Record{CorrelationID: "a", AmountCents: payment.ToCents(19.90), Processor: payment.Default, RequestedAt: time.Now()})
	_ = store.Save(ctx, payment.Record{CorrelationID: "b", AmountCents: payment.ToCents(5.00), Processor: payment.Fallback, RequestedAt: time.Now()})

	h := newTestRouter(10, store)
	rec := do(t, h, http.MethodPost, "/purge-payments", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, rec.Code)
	}

	s, err := store.Summary(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if s != (payment.Summary{}) {
		t.Errorf("expected empty store after purge, got %+v", s)
	}
}

func TestPurgeStoreError(t *testing.T) {
	h := newTestRouter(10, failingStore{})
	rec := do(t, h, http.MethodPost, "/purge-payments", "")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected status %d, got %d", http.StatusInternalServerError, rec.Code)
	}
}

func TestRouterRejectsWrongMethodAndPath(t *testing.T) {
	cases := []struct {
		method     string
		target     string
		wantStatus int
	}{
		{http.MethodGet, "/payments", http.StatusMethodNotAllowed},
		{http.MethodPost, "/payments-summary", http.StatusMethodNotAllowed},
		{http.MethodGet, "/purge-payments", http.StatusMethodNotAllowed},
		{http.MethodGet, "/unknown", http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.method+" "+tc.target, func(t *testing.T) {
			h := newTestRouter(10, storage.NewMemory())
			rec := do(t, h, tc.method, tc.target, "")
			if rec.Code != tc.wantStatus {
				t.Errorf("expected status %d, got %d", tc.wantStatus, rec.Code)
			}
		})
	}
}
