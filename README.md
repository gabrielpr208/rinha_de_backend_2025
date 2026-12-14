# Rinha de Backend 2025: Payment Intermediary in Go

![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-7-DC382D?logo=redis&logoColor=white)
![nginx](https://img.shields.io/badge/nginx-1.27-009639?logo=nginx&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)
![k6](https://img.shields.io/badge/load%20test-k6-7D64FF?logo=k6&logoColor=white)

A backend that receives payment requests and forwards them to two external payment processors that become slow or fail without warning. It routes each payment to the cheapest processor that is available, never charges a payment twice, and keeps its own records consistent with the processors' audit. It does all this on 1.5 CPU and 350 MB of RAM shared by every container.

Built for the [Rinha de Backend 2025](https://github.com/zanfranceschi/rinha-de-backend-2025), a Brazilian community backend challenge, as a project for the Programming Languages course (2026.2).

## Highlights

- **0 inconsistencies and 0 lost payments** in the official k6 load test: 15,211 payments with up to 500 concurrent users while the processors fail and slow down.
- **Two stateless API instances** behind nginx, coordinated through Redis.
- **Distributed, rate-limited health check**: the processors allow one health call every 5 seconds, so the instances elect a single caller per processor with a Redis lock.
- **No double charging after timeouts**: a payment whose outcome is unknown is pinned to the same processor and retried with the same timestamp, and the processor's duplicate response is treated as success.
- **Standard library first**: HTTP, JSON and concurrency use only Go's standard library (`net/http`, goroutines, channels, `sync/atomic`). The only runtime dependency is the Redis client.
- **Tested without external services**: unit tests use `httptest` and an in-memory Redis ([miniredis](https://github.com/alicebob/miniredis)).

## The challenge

The backend sits between clients and two Payment Processors:

| Processor | Fee | Behavior during the test |
|---|---|---|
| `default` | lower | becomes slow or fails at times |
| `fallback` | higher | becomes slow or fails at times |

- **Score**: the profit, that is, the total amount processed minus the fees.
- **Penalty**: 35% of the score if `GET /payments-summary` ever disagrees with the processors' own records.
- **Bonus**: 2% for each millisecond of p99 latency below 11 ms.
- **Constraints**: at least two API instances behind a load balancer on port 9999, and 1.5 CPU and 350 MB in total.

### API

| Endpoint | Description |
|---|---|
| `POST /payments` | Body `{"correlationId": "<uuid>", "amount": 19.90}`. Validates and accepts the payment with `202 Accepted`. |
| `GET /payments-summary?from=<ISO>&to=<ISO>` | Totals per processor in a time window: `{"default": {"totalRequests", "totalAmount"}, "fallback": {...}}`. |
| `POST /purge-payments` | Clears all records (used by the test setup). |

## Architecture

```mermaid
flowchart LR
    client[k6 load test] --> nginx[nginx :9999<br/>load balancer]
    nginx --> api1[api1]
    nginx --> api2[api2]
    api1 <--> redis[(Redis<br/>payments + health status)]
    api2 <--> redis
    api1 --> ppd[Payment Processor<br/>default]
    api1 --> ppf[Payment Processor<br/>fallback]
    api2 --> ppd
    api2 --> ppf
```

Inside each API instance:

```mermaid
flowchart LR
    H[HTTP handler] -- enqueue --> Q[[buffered channel]]
    Q --> W[worker goroutines]
    W -- which processor? --> M[health monitor<br/>atomic snapshot]
    W -- POST /payments --> P[payment processors]
    W -- ZADD --> R[(Redis)]
    W -. retry with backoff .-> Q
```

1. `POST /payments` validates the request, puts it in a buffered channel and returns `202` right away. The client never waits for a processor.
2. A pool of worker goroutines takes payments from the channel and asks the health monitor which processor to use.
3. The worker sends the payment. When the processor accepts it, the worker saves it in Redis, tagged with the processor that charged it.
4. `GET /payments-summary` adds up the records in Redis for the requested time window.

## Design decisions

### Accept fast, process in the background

Accepting a payment is just validation plus a non-blocking send to a channel. That keeps the latency of `POST /payments` independent of how slow the processors are. When the queue is full the API answers `503` instead of blocking.

### A distributed health check under a rate limit

Each processor exposes `GET /payments/service-health`, but answers `429` to more than one call every 5 seconds. With two instances, only one of them may call it.

- **Electing a caller**: every second, each instance tries to take `health:lock:<processor>` in Redis with `SET NX` and a 5.5 s TTL. Only the winner calls the processor, and it stores the result in Redis with a timestamp and a 15 s TTL.
- **Reading the status**: every instance reads the stored status once per second into an `atomic.Pointer`. Workers read health in memory, with no lock and no network call.
- **Stale data**: a status older than 12 s is ignored, so a crashed checker can't keep a processor marked as failing.

### Choosing a processor

The `default` processor is cheaper, so it is always tried first unless it is reported as failing. If the call fails with a 5xx or a connection error, the worker tries the other processor in the same attempt. When both are failing, the worker doesn't call either and waits for the next retry.

### Retries without double charging

Failed payments go back to the queue after an exponential backoff with jitter: a 10 ms base, doubling up to 1 s, using `time.AfterFunc`, so no worker sleeps. A timeout is the hard case, because the processor may have charged the payment even though the response never arrived. To be safe:

- the payment is **pinned** to the processor that timed out and is never sent to the other one, which would charge it twice;
- the retry reuses the **same `requestedAt`**, so both sides store the same timestamp;
- a `422` reply, which means the processor already has this `correlationId`, is treated as **success** and recorded;
- any other `4xx` reply means an invalid payment, which is dropped without a retry.

### Staying consistent with the audit

While the test runs, it compares the backend's summary with the processors' records every 10 s, over the window from 15 s ago to 1.5 s ago, filtered by `requestedAt`.

The first load test scored **10 inconsistencies**, which cost the 35% penalty. The cause: `requestedAt` was set when the payment was **received**. While the processors were down, payments waited in the queue. When the processors came back, they were sent with old timestamps that already fell inside the audit window. A payment caught between "the processor recorded it" and "the backend saved it" was counted by one side and not by the other.

The fix was to set `requestedAt` right **before sending** to the processor, and to keep it on retries after a timeout. A payment in transit then always falls outside the window that is checked. The result was **0 inconsistencies**, and the score went up by 43%.

### Storage: Redis sorted sets

Each processor has a sorted set. The score is `requestedAt` in milliseconds and the member is `<amountInCents>_<correlationId>`:

- a time window becomes one `ZRANGE ... BYSCORE` query;
- writing the same payment twice changes nothing, because the member is the same;
- amounts are stored as **integer cents**, so totals carry no floating-point error.

### Resource budget

| Service | CPU | Memory |
|---|---|---|
| nginx | 0.15 | 20 MB |
| api1 | 0.55 | 100 MB |
| api2 | 0.55 | 100 MB |
| redis (no persistence) | 0.25 | 130 MB |
| **Total** | **1.5** | **350 MB** |

The API image is a multi-stage build that produces a static binary (`CGO_ENABLED=0`, `-ldflags="-s -w"`) on top of `FROM scratch`.

## Results

Official test script (`rinha.js`: 60 s, up to 500 concurrent users), run locally:

| Metric | Result |
|---|---|
| Payments requested | 15,211 |
| Payments recorded | 15,211 (lag 0) |
| Inconsistencies | **0** |
| Sent to `default` / `fallback` | 13,073 / 2,138 |
| Score (net profit) | 280,233.59 |
| p99 | 24.86 ms (8.67 ms in an earlier run) |

The fallback was used only while the default processor was down. The p99 varies a lot between local runs. Most of the variation comes from CPU throttling when a container uses up its share of the 1.5 CPU limit.

## Tech stack

- **Go 1.26**: `net/http` (method-based routing in `ServeMux`), `encoding/json`, goroutines, channels and `sync/atomic`
- **Redis 7** with [go-redis](https://github.com/redis/go-redis): shared storage and coordination between the instances
- **nginx**: load balancer with keep-alive connections to the APIs
- **Docker Compose**: the whole stack, with CPU and memory limits
- **k6**: the official load test
- **Tests**: `testing`, `httptest` and [miniredis](https://github.com/alicebob/miniredis)

## Project structure

```
cmd/api/main.go          entry point: wires the components and starts the server
internal/config/         environment variables
internal/payment/        domain types (Request, Record, Summary) and validation
internal/httpapi/        HTTP handlers and routes
internal/worker/         queue, worker pool, retries and processor routing
internal/healthcheck/    distributed health checker, monitor and processor ordering
internal/processor/      HTTP client for the payment processors
internal/storage/        Store interface with Redis and in-memory implementations
Dockerfile               multi-stage build, final image FROM scratch
docker-compose.yml       nginx + 2 APIs + Redis, with resource limits
nginx.conf               load balancer on port 9999
```

## Running locally

**Prerequisites:** Go 1.26+, Docker with Docker Compose, and [k6](https://grafana.com/docs/k6/latest/set-up/install-k6/) for the load test.

**1. Start the Payment Processors** from the official challenge repository. This also creates the `payment-processor` network the backend joins:

```bash
git clone https://github.com/zanfranceschi/rinha-de-backend-2025.git
cd rinha-de-backend-2025/payment-processor
docker compose up -d        # on ARM: docker compose -f docker-compose-arm64.yml up -d
```

**2. Start the backend** (nginx, two API instances and Redis, on port 9999):

```bash
git clone https://github.com/gabrielpr208/rinha_de_backend_2025.git
cd rinha_de_backend_2025
make up
```

**3. Try it:**

```bash
curl -X POST localhost:9999/payments \
  -H 'Content-Type: application/json' \
  -d '{"correlationId":"4a7901b8-7d26-4d9d-aa19-4dc1c7cf60b3","amount":19.90}'

curl localhost:9999/payments-summary
```

**4. Run the load test:**

```bash
cd rinha-de-backend-2025/rinha-test
k6 run rinha.js             # results go to partial-results.json
```

Restart the APIs between runs (`make down && make up`), so payments still being retried from the previous run don't affect the next one. To shut everything down, stop the backend first, then the processors.

For development without Docker, run Redis on `localhost:6379` and start a single instance with `make run`. It listens on `:8080` and expects the processors on `localhost:8001` and `localhost:8002`.

### Configuration

| Variable | Default | Description |
|---|---|---|
| `PORT` | `8080` | HTTP port |
| `PAYMENT_PROCESSOR_URL_DEFAULT` | `http://localhost:8001` | Default processor URL |
| `PAYMENT_PROCESSOR_URL_FALLBACK` | `http://localhost:8002` | Fallback processor URL |
| `REDIS_ADDRESS` | `localhost:6379` | Redis address |
| `WORKERS` | `10` | Worker goroutines per instance |
| `QUEUE_SIZE` | `10000` | Queue capacity per instance |
| `INSTANCE_ID` | hostname | Instance name, stored as the owner of the health-check lock |

## Tests

```bash
make test        # go test ./...
```

No Redis and no processors are needed:

- **`httpapi`**: request validation, status codes, the summary JSON contract with time filters, and routing.
- **`worker`**: how each processor response is handled: save, fall back, drop or re-queue.
- **`processor`**: how HTTP statuses and network errors are classified.
- **`healthcheck`**: the Redis lock, storing and refreshing the status, and processor ordering.
- **`storage`**: the Redis store (on miniredis) and the in-memory store.

## Possible improvements

- **Lower the p99**: rebalance CPU between nginx and Redis, and smooth the worker bursts that compete with the HTTP handler for CPU.
- **Aggregate in Redis**: compute the summary in Redis (a Lua script or running counters) instead of fetching every record.
- **Smarter routing**: use the processors' reported `minResponseTime` when choosing between them.
- **Graceful shutdown**: finish the queued payments before the process exits.
