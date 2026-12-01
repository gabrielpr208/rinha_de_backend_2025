package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port                 string // porta HTTP da instância (o nginx expõe a 9999)
	DefaultProcessorURL  string
	FallbackProcessorURL string
	RedisAddress         string
	Workers              int // quantas goroutines consomem a fila de pagamentos
	QueueSize            int // capacidade do canal de pagamentos pendentes
	InstanceID           string
}

func Load() Config {
	return Config{
		Port:                 getEnv("PORT", "8080"),
		DefaultProcessorURL:  getEnv("PAYMENT_PROCESSOR_URL_DEFAULT", "http://localhost:8001"),
		FallbackProcessorURL: getEnv("PAYMENT_PROCESSOR_URL_FALLBACK", "http://localhost:8002"),
		RedisAddress:         getEnv("REDIS_ADDRESS", "localhost:6379"),
		Workers:              getEnvInt("WORKERS", 10),
		QueueSize:            getEnvInt("QUEUE_SIZE", 10000),
		InstanceID:           getEnv("INSTANCE_ID", hostname()),
	}
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return fallback
}

func hostname() string {
	name, err := os.Hostname()
	if err == nil {
		return name
	}
	return "Desconhecida"
}
