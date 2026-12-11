package processor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
)

var (
	ErrUnavailable = errors.New("payment processor unavailable")
	ErrDuplicate   = errors.New("payment processor already processed this correlationId")
	ErrRejected    = errors.New("payment processor rejected the payment")
	ErrTimeout     = errors.New("payment processor exceeded timeout")
)

type Client struct {
	Name    payment.Processor
	baseURL string
	http    *http.Client
}

func NewClient(name payment.Processor, baseURL string) *Client {
	return &Client{
		Name:    name,
		baseURL: baseURL,
		http: &http.Client{
			Timeout: 2 * time.Second,
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 100,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

func (c *Client) Pay(ctx context.Context, req payment.ProcessorRequest) error {
	body, err := json.Marshal(req)
	if err != nil {
		return err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/payments", bytes.NewReader(body))
	if err != nil {
		return err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(httpReq)

	var netErr net.Error

	if errors.As(err, &netErr) && netErr.Timeout() {
		return fmt.Errorf("%w: %v", ErrTimeout, err)
	}

	if err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	case resp.StatusCode >= 500:
		return fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	case resp.StatusCode == http.StatusUnprocessableEntity:
		return fmt.Errorf("%w: %s, status %d", ErrDuplicate, c.Name, resp.StatusCode)
	default:
		return fmt.Errorf("%w: %s, status %d", ErrRejected, c.Name, resp.StatusCode)
	}
}

type HealthStatus struct {
	Failing         bool `json:"failing"`
	MinResponseTime int  `json:"minResponseTime"`
}

func (c *Client) Health(ctx context.Context) (HealthStatus, error) {
	var hs HealthStatus
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/payments/service-health", nil)
	if err != nil {
		return hs, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return hs, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return hs, fmt.Errorf("health-check: status %d", resp.StatusCode)
	}
	err = json.NewDecoder(resp.Body).Decode(&hs)
	return hs, err
}
