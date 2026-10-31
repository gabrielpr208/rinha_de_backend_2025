// Package httpapi define as rotas HTTP expostas pelo backend.
package httpapi

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/gabrielpr208/Projeto-LP/internal/payment"
	"github.com/gabrielpr208/Projeto-LP/internal/storage"
	"github.com/gabrielpr208/Projeto-LP/internal/worker"
)

type Handler struct {
	pool  *worker.Pool
	store storage.Store
}

// NewRouter usa o ServeMux da biblioteca padrão. Desde o Go 1.22 ele aceita
// método + caminho no padrão ("POST /payments"), então não precisa de framework.
func NewRouter(pool *worker.Pool, store storage.Store) http.Handler {
	h := &Handler{pool: pool, store: store}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /payments", h.createPayment)
	mux.HandleFunc("GET /payments-summary", h.summary)
	mux.HandleFunc("POST /purge-payments", h.purge) // útil para testes locais
	return mux
}

func (h *Handler) createPayment(w http.ResponseWriter, r *http.Request) {
	var req payment.Request
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "json inválido", http.StatusBadRequest)
		return
	}
	// TODO: validar se correlationId é um UUID de verdade.
	if req.CorrelationID == "" || req.Amount <= 0 {
		http.Error(w, "correlationId e amount são obrigatórios", http.StatusUnprocessableEntity)
		return
	}
	if !h.pool.Enqueue(req) {
		http.Error(w, "fila cheia", http.StatusServiceUnavailable)
		return
	}
	// O desafio aceita qualquer 2xx e não valida o corpo.
	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	from, err := parseTime(r.URL.Query().Get("from"))
	if err != nil {
		http.Error(w, "from inválido", http.StatusBadRequest)
		return
	}
	to, err := parseTime(r.URL.Query().Get("to"))
	if err != nil {
		http.Error(w, "to inválido", http.StatusBadRequest)
		return
	}

	s, err := h.store.Summary(r.Context(), from, to)
	if err != nil {
		log.Printf("erro no summary: %v", err)
		http.Error(w, "erro interno", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s)
}

func (h *Handler) purge(w http.ResponseWriter, r *http.Request) {
	if err := h.store.Purge(r.Context()); err != nil {
		http.Error(w, "erro interno", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

// parseTime aceita string vazia (parâmetro ausente) e timestamps ISO 8601
// como "2020-07-10T12:34:56.000Z".
func parseTime(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}
