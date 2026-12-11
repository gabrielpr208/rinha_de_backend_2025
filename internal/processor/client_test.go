package processor

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
)

func TestPayClassifiesStatus(t *testing.T) {
	cases := []struct {
		name    string
		status  int
		wantErr error
	}{
		{"200 success", http.StatusOK, nil},
		{"422 duplicate", http.StatusUnprocessableEntity, ErrDuplicate},
		{"400 invalid payload", http.StatusBadRequest, ErrRejected},
		{"404 other 4xx", http.StatusNotFound, ErrRejected},
		{"500 unavailable", http.StatusInternalServerError, ErrUnavailable},
		{"503 unavailable", http.StatusServiceUnavailable, ErrUnavailable},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			c := NewClient(payment.Default, srv.URL)
			err := c.Pay(context.Background(), payment.ProcessorRequest{
				CorrelationID: "4a7901b8-7d26-4d9d-aa19-4dc1c7cf60b3",
				Amount:        19.90,
				RequestedAt:   time.Now().UTC(),
			})

			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("expected nil, got %v", err)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestPayUnreachableIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	c := NewClient(payment.Default, url)
	err := c.Pay(context.Background(), payment.ProcessorRequest{CorrelationID: "x", Amount: 1})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
}
