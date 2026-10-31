.PHONY: run build test fmt vet up down logs image

# Roda uma instância local, fora do Docker (aponta para localhost:8001/8002)
run:
	go run ./cmd/api

build:
	go build -o bin/api ./cmd/api

test:
	go test ./...

fmt:
	go fmt ./...

vet:
	go vet ./...

# Sobe nginx + 2 APIs + redis (os Payment Processors precisam estar no ar antes)
up:
	docker compose up --build -d

down:
	docker compose down

logs:
	docker compose logs -f api1 api2

# Imagem para a submissão (precisa ser linux/amd64)
image:
	docker buildx build --platform linux/amd64 -t seu-usuario/rinha-backend-2025-go:latest .
