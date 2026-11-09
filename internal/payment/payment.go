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

type Record struct {
	CorrelationID string
	AmountCents   int64
	Processor     Processor
	RequestedAt   time.Time
}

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

func IsValidUUID(s string) bool {

	if len(s) != 36 {
		return false
	}

	for i := 0; i < len(s); i++ {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if s[i] != '-' {
				return false
			}
		} else {
			isHex := ('0' <= s[i] && s[i] <= '9') || ('a' <= s[i] && s[i] <= 'f') || ('A' <= s[i] && s[i] <= 'F')
			if !(isHex) {
				return false
			}
		}

	}

	return true

}
