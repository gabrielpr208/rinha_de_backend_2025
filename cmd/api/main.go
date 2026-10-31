// Ponto de entrada da API. Aqui só "montamos as peças": config, storage,
// clientes dos processors, pool de workers e servidor HTTP.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/seu-usuario/rinha-backend-2025-go/internal/config"
	"github.com/seu-usuario/rinha-backend-2025-go/internal/httpapi"
	"github.com/seu-usuario/rinha-backend-2025-go/internal/payment"
	"github.com/seu-usuario/rinha-backend-2025-go/internal/processor"
	"github.com/seu-usuario/rinha-backend-2025-go/internal/storage"
	"github.com/seu-usuario/rinha-backend-2025-go/internal/worker"
)

func main() {
	cfg := config.Load()

	// ctx é cancelado quando o container recebe SIGTERM (docker compose down) ou Ctrl+C.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// TODO: trocar por um Store compartilhado entre as instâncias (Redis, Postgres...).
	store := storage.NewMemory()

	def := processor.NewClient(payment.Default, cfg.DefaultProcessorURL)
	fallback := processor.NewClient(payment.Fallback, cfg.FallbackProcessorURL)

	pool := worker.NewPool(cfg.QueueSize, def, fallback, store)
	pool.Start(ctx, cfg.Workers)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           httpapi.NewRouter(pool, store),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("API ouvindo na porta %s (%d workers)", cfg.Port, cfg.Workers)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("servidor HTTP: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("encerrando...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
