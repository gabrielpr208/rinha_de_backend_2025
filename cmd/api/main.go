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

	"github.com/gabrielpr208/projeto-lp/internal/config"
	"github.com/gabrielpr208/projeto-lp/internal/healthcheck"
	"github.com/gabrielpr208/projeto-lp/internal/httpapi"
	"github.com/gabrielpr208/projeto-lp/internal/payment"
	"github.com/gabrielpr208/projeto-lp/internal/processor"
	"github.com/gabrielpr208/projeto-lp/internal/storage"
	"github.com/gabrielpr208/projeto-lp/internal/worker"
	"github.com/redis/go-redis/v9"
)

func main() {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddress})
	defer rdb.Close()
	store := storage.NewSharedMemory(rdb)

	def := processor.NewClient(payment.Default, cfg.DefaultProcessorURL)
	fallback := processor.NewClient(payment.Fallback, cfg.FallbackProcessorURL)

	monitor := healthcheck.NewMonitor(rdb)
	monitor.Refresh(ctx)
	monitor.Start(ctx)

	pool := worker.NewPool(cfg.QueueSize, def, fallback, store, monitor)
	pool.Start(ctx, cfg.Workers)

	checker := healthcheck.NewChecker(rdb, cfg.InstanceID, def, fallback)
	checker.Start(ctx)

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
