# FlashCache — Distributed Key‑Value Cache (Go)

FlashCache is a distributed, in‑memory key‑value cache built to learn and demonstrate real production building blocks: consistent hashing, service discovery, high‑performance gRPC, LRU + TTL memory management, and first‑class observability. Think of it as an educational, production‑style Redis‑adjacent system with modern Go practices.

## Why I built this

- Understand distributed systems beyond whiteboard theory: hashing, failover, rebalancing
- Practice production concerns: backpressure, instrumentation, graceful shutdown, CI/CD, containers, k8s
- Showcase an end‑to‑end stack with tests (unit/integration/chaos) and dashboards you can demo live

## What it does (high‑level)

- Distributes keys across nodes via consistent hashing (virtual nodes)
- Forwards requests to the responsible node transparently
- Exposes a gRPC API (Get/Set/Delete/MultiGet/MultiSet/Increment, GetStats, HealthCheck)
- Manages memory with TTL and LRU eviction; backpressure when near/full
- Discovers peers via etcd (keepalive, watcher, optional leader election), or static env list
- Emits rich Prometheus metrics with node/method labels; comes with Grafana dashboards

## Repo structure

```
cmd/flashcache/          # server entrypoint
internal/
  cache/                 # TTL, LRU, stats, per-key increment
  hashring/              # consistent hashing
  cluster/               # etcd registry, watcher, (optional) leader election
  grpcserver/            # server handlers + protobuf stubs
  grpcclient/            # inter-node client pool
  metrics/               # Prometheus metrics (node/method labeled)
api/proto/               # protobuf definitions
pkg/client/              # Go client SDK
sdk/node/                # Node.js client (grpc-js)
deploy/                  # docker-compose + Kubernetes manifests
tests/                   # unit, integration, chaos, benchmarks
```

## Run it locally (Docker Compose)

This boots two cache nodes, etcd, Prometheus, and Grafana.

```bash
docker compose -f deploy/docker-compose/docker-compose.yml up
```

- Health: http://localhost:8080/healthz and http://localhost:8081/healthz
- Prometheus: http://localhost:9095
- Grafana: http://localhost:3000 (dashboard preloaded)

Try RPCs quickly with the Go SDK (in another terminal):

```bash
go run cmd/flashcache/main.go  # optional: run a local node instead of compose
```

Go client example:

```go
c, _ := client.New(client.Options{Addresses: []string{":50051", ":50052"}})
_ = c.Set(context.Background(), "user:1", []byte("alice"), 60)
v, ok, _ := c.Get(context.Background(), "user:1")
fmt.Println(string(v), ok)
```

Node client example:

```js
const { Client } = require('./sdk/node');
const c = new Client(['localhost:50051','localhost:50052']);
await c.set('user:1', Buffer.from('alice'), 60);
const resp = await c.get('user:1');
console.log(resp);
```

## Kubernetes (optional)

```bash
kubectl apply -f deploy/k8s/flashcache-services.yaml
kubectl apply -f deploy/k8s/flashcache-statefulset.yaml
kubectl apply -f deploy/k8s/hpa.yaml   # optional autoscaling
```

Prometheus Operator (optional, if CRDs installed):

```bash
kubectl apply -f deploy/k8s/servicemonitor.yaml
kubectl apply -f deploy/k8s/prom-operator/prometheus.yaml
kubectl apply -f deploy/k8s/prom-operator/grafana.yaml
```

## Observability

- Metrics: node/method labeled counters and histograms (requests, latency, hits/misses, forwarded by op, memory, keys, evictions)
- Dashboards: prebuilt Grafana panels for RPS, p50/p95/p99, memory vs max, evictions, keys/node, forwarded
- Docs:
  - Quickstart: `docs/quickstart.md`
  - Config reference: `docs/config.md`
  - Dashboard guide: `docs/dashboard.md`
  - TLS guide: `docs/tls.md`

## Development

- Generate protobuf stubs (requires protoc + plugins):
```bash
make proto
```
- Run tests (unit/integration/chaos):
```bash
go test -race ./...
```
- Run benchmarks (cache + RPC percentiles):
```bash
go test -bench=. -benchmem ./tests/benchmarks
```

## Configuration (common envs)

- `ETCD_ENDPOINTS` — enable discovery, e.g. `http://localhost:2379`
- `NODES` — static peer list (fallback), e.g. `":50051, :50052"`
- `MAX_MEM_BYTES` / `MAX_VALUE_BYTES` — memory and per‑value limits
- TLS: `TLS_CERT_FILE`, `TLS_KEY_FILE` (server), `GRPC_TLS=1`, `GRPC_TLS_CA` (client)

## Design choices (short version)

- Availability over strong consistency: cache values are eventually consistent; TTL bounds staleness
- Consistent hashing minimizes key movement on node join/leave and requires no central coordinator
- gRPC for performance and type‑safety, with protobuf as a stable contract
- Backpressure returns `ResourceExhausted` and retry‑after hints near/full memory

