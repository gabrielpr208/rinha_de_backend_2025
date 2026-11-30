# Projeto da disciplina Linguagens de Programação 2026.2

Backend em Go que intermedia pagamentos entre o cliente e dois Payment Processors
(`default`, taxa menor, e `fallback`, taxa maior), conforme as
[instruções da Rinha 2025](https://github.com/zanfranceschi/rinha-de-backend-2025).

Usa a biblioteca padrão do Go (`net/http`, `encoding/json`, goroutines e channels) e, como
dependências externas, o cliente [`go-redis`](https://github.com/redis/go-redis) e, só nos
testes, o [`miniredis`](https://github.com/alicebob/miniredis).

## Arquitetura

```
k6 ──► nginx :9999 ──► api1 :8080 ─┐
                   └─► api2 :8080 ─┼──► payment-processor-default:8080
                                   └──► payment-processor-fallback:8080
                     (api1 e api2 salvam os pagamentos no redis :6379, compartilhado)
```

Fluxo de um pagamento:

1. `POST /payments` valida o JSON, coloca na fila (um `chan` do Go) e responde `202` na hora.
2. Workers (goroutines) consomem a fila e enviam ao processor `default`; se falhar, ao `fallback`.
3. Quando um processor aceita, o pagamento é salvo no `Store` com qual processor foi usado.
4. `GET /payments-summary` soma o que está no `Store`, filtrando por `from`/`to`.

## Estrutura

```
cmd/api/main.go            ponto de entrada: monta as peças e sobe o servidor
internal/config/           leitura de variáveis de ambiente
internal/payment/          tipos de domínio (Request, Record, Summary...)
internal/httpapi/          handlers HTTP (rotas do desafio)
internal/worker/           fila + pool de workers  ← estratégia principal mora aqui
internal/processor/        cliente HTTP dos Payment Processors (pay + health-check)
internal/storage/          interface Store + implementação Redis (SharedMemory) e em memória
Dockerfile                 build multi-stage, imagem final FROM scratch
docker-compose.yml         nginx + 2 APIs + redis, com limites de CPU/memória
nginx.conf                 load balancer na porta 9999
```

`internal/` é uma convenção do Go: pacotes ali dentro só podem ser importados
por este módulo.

## Pré-requisitos

- Go 1.26+
- Docker e Docker Compose
- O repositório oficial da Rinha clonado em algum lugar (para os Payment Processors e o teste k6)

```bash
git clone https://github.com/zanfranceschi/rinha-de-backend-2025.git
```

## Rodando

**1. Suba os Payment Processors** (isso cria a rede `payment-processor`):

```bash
cd rinha-de-backend-2025/payment-processor
docker compose up -d          # em Mac M1/M2/M3: docker compose -f docker-compose-arm64.yml up -d
```

Eles ficam acessíveis em http://localhost:8001 (default) e http://localhost:8002 (fallback).

**2a. Desenvolvimento rápido (sem Docker para a API):**

A API precisa de um Redis em `localhost:6379` (ou no endereço da variável `REDIS_ADDRESS`):

```bash
docker run -d --name redis -p 6379:6379 redis:7-alpine
make run    # equivale a: go run ./cmd/api  → escuta em :8080
```

**2b. Stack completa, como na Rinha:**

```bash
make up     # nginx + api1 + api2 + redis → escuta em :9999
```

**3. Teste manual:**

```bash
curl -X POST localhost:9999/payments \
  -H 'Content-Type: application/json' \
  -d '{"correlationId":"4a7901b8-7d26-4d9d-aa19-4dc1c7cf60b3","amount":19.90}'

curl localhost:9999/payments-summary
```

(Use a porta `8080` se estiver no modo `make run`.)

**4. Simular falhas nos processors** (token padrão `123`):

```bash
curl -X PUT localhost:8001/admin/configurations/failure \
  -H 'X-Rinha-Token: 123' -H 'Content-Type: application/json' -d '{"failure":true}'
```

**5. Teste de carga oficial:** siga o `rinha-test/README.md` do repositório da Rinha (usa k6).

## Próximos passos (TODOs no código)

- [ ] **Health-check.** Usar `GET /payments/service-health` para escolher o processor.
      Limite: 1 chamada a cada 5s por processor, e são duas instâncias — só uma deve consultar
      e guardar o resultado no Redis para a outra ler.
- [ ] **Retry com backoff** em `worker.process` em vez do `Sleep` fixo de 50ms.
- [ ] **Esperar o `default` antes de usar o `fallback`.** O fallback cobra taxa maior; se o default
      está só lento ou instável, pode valer reenfileirar e esperar em vez de mandar para o fallback.
- [x] **Tratar respostas 4xx** em `processor.Pay`. `422` (correlationId já existe — acontece quando
      uma tentativa anterior deu timeout mas foi processada) conta como sucesso naquele processor;
      outros 4xx (`400`, payload inválido) descartam o pagamento sem fallback nem reenfileirar.
      Comportamento confirmado testando os processors oficiais.
- [ ] **Otimizar o summary no Redis.** `SharedMemory.Summary` traz todos os membros do sorted set
      com `ZRANGE` e soma em Go. Com muitos pagamentos isso pesa; considerar somar no próprio
      Redis (script Lua) e buscar as duas chaves num pipeline.
- [ ] **Ajustar** timeouts do cliente HTTP, número de workers e tamanho da fila.
- [ ] **Mais testes.** O `storage` já tem testes; faltam `httpapi` (handlers com `httptest`),
      `worker` e `processor`.
