package payment

import "time"

type Request struct {
	CorrelationID string  `json:"correlationId"`
	Amount        float64 `json:"amount"`
}

type ProcessorRequest struct {
	CorrelationID string    `json:"correlationId"`
	Amount        float64   `json:"amount"`
	RequestedAt   time.Time `json:"requestedAt"`
}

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

func ToCents(amount float64) int64 {
	if amount < 0 {
		return int64(amount*100 - 0.5)
	}
	return int64(amount*100 + 0.5)
}
