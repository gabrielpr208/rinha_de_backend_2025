package processor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gabrielpr208/projeto-lp/internal/payment"
)

var (
	// ErrUnavailable: falha de rede, timeout ou 5xx. Vale tentar de novo ou usar outro processor.
	ErrUnavailable = errors.New("payment processor indisponível")
	// ErrDuplicate: 422, o processor já tem um pagamento com esse correlationId.
	// Acontece quando uma tentativa anterior deu timeout mas foi processada mesmo assim.
	ErrDuplicate = errors.New("payment processor já processou esse correlationId")
	// ErrRejected: outros 4xx (ex.: 400 por payload inválido). Tentar de novo não resolve.
	ErrRejected = errors.New("payment processor recusou o pagamento")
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
			// TODO: ajustar. Timeout curto demais desiste de pagamentos lentos;
			// longo demais trava os workers quando o processor está degradado.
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
	switch {
	case resp.StatusCode == http.StatusTooManyRequests:
		return hs, errors.New("health-check: 429 too many requests")
	case resp.StatusCode >= 500:
		return hs, fmt.Errorf("health-check: status %d", resp.StatusCode)
	}
	err = json.NewDecoder(resp.Body).Decode(&hs)
	return hs, err
}
