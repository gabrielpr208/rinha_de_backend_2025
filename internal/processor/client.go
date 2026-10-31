// Package processor é o cliente HTTP dos Payment Processors (default e fallback).
package processor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gabrielpr208/Projeto-LP/internal/payment"
)

// ErrUnavailable indica que o processor respondeu 5xx (ou não respondeu).
var ErrUnavailable = errors.New("payment processor indisponível")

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

// Pay envia o pagamento. Retorna nil apenas se o processor respondeu 2xx.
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
	default:
		// 4xx: provavelmente pagamento duplicado ou payload inválido.
		// TODO: decidir o que fazer (ex.: 422 com correlationId já existente).
		return fmt.Errorf("processor %s recusou: status %d", c.Name, resp.StatusCode)
	}
}

// HealthStatus é a resposta de GET /payments/service-health.
type HealthStatus struct {
	Failing         bool `json:"failing"`
	MinResponseTime int  `json:"minResponseTime"`
}

// Health consulta o health-check. Lembrete: limite de 1 chamada a cada 5s
// por processor — e são DUAS instâncias da API. Coordenem quem chama.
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
	if resp.StatusCode == http.StatusTooManyRequests {
		return hs, errors.New("health-check: 429 too many requests")
	}
	err = json.NewDecoder(resp.Body).Decode(&hs)
	return hs, err
}
