// Package payment define os tipos de domínio compartilhados pelo resto da aplicação.
package payment

import "time"

// Request é o corpo que chega no nosso POST /payments.
type Request struct {
	CorrelationID string  `json:"correlationId"`
	Amount        float64 `json:"amount"`
}

// ProcessorRequest é o corpo enviado ao POST /payments dos Payment Processors.
type ProcessorRequest struct {
	CorrelationID string    `json:"correlationId"`
	Amount        float64   `json:"amount"`
	RequestedAt   time.Time `json:"requestedAt"`
}

// Processor identifica qual Payment Processor processou o pagamento.
type Processor string

const (
	Default  Processor = "default"
	Fallback Processor = "fallback"
)

// Record é o que guardamos depois que um processor aceitou o pagamento.
// O valor fica em centavos (int64) para a soma do summary não acumular
// erro de ponto flutuante — inconsistência no summary gera penalidade.
type Record struct {
	CorrelationID string
	AmountCents   int64
	Processor     Processor
	RequestedAt   time.Time
}

// Totals e Summary formam a resposta do GET /payments-summary.
type Totals struct {
	TotalRequests int64   `json:"totalRequests"`
	TotalAmount   float64 `json:"totalAmount"`
}

type Summary struct {
	Default  Totals `json:"default"`
	Fallback Totals `json:"fallback"`
}

// ToCents converte reais para centavos arredondando corretamente (19.90 -> 1990).
func ToCents(amount float64) int64 {
	if amount < 0 {
		return int64(amount*100 - 0.5)
	}
	return int64(amount*100 + 0.5)
}
