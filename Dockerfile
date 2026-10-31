# Etapa 1: compila o binário estático
FROM golang:1.24-alpine AS build
WORKDIR /src

# Copia só os arquivos de dependência primeiro para aproveitar o cache do Docker
COPY go.mod go.sum* ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o /api ./cmd/api

# Etapa 2: imagem final mínima (só o binário, alguns MB)
FROM scratch
COPY --from=build /api /api
EXPOSE 8080
ENTRYPOINT ["/api"]
