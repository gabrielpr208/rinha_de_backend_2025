package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port                 string
	DefaultProcessorURL  string
	FallbackProcessorURL string
	RedisAddress         string
	Workers              int
	QueueSize            int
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
	return "Unknown"
}
