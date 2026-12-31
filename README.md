# structural-sensor-mesh

A small, complete structural health monitoring ingestion gateway: sensors
on a bridge or tower (strain, vibration, tilt, temperature) stream
readings in over gRPC, a deterministic rule engine flags anomalies in
real time, and a Terraform module targets GCP (Cloud Run + Cloud SQL) for
deployment.

It runs entirely on a laptop — clone it, run two scripts. No GCP account,
no billing.

## Why this exists

A gateway that only takes one reading per call doesn't match how
structural monitoring actually works: an edge box on a bridge aggregates
dozens of sensors and uploads in batches, not one HTTP request per strain
gauge per second. This project has both paths for real — a unary `Ingest`
RPC for a single sensor talking directly, and a client-streaming
`StreamReadings` RPC for a gateway pushing a batch over one connection —
and the same rule engine runs either way.

## Architecture

```mermaid
flowchart LR
    Sensor[Single sensor] -->|unary Ingest| Service[ingest-service\nGo, gRPC]
    Gateway[Edge gateway\naggregating many sensors] -->|client-streaming StreamReadings| Service
    Service -->|evaluate rules| Anomaly[internal/anomaly]
    Service -->|read/write| PG[(Postgres\nreadings, alerts)]
    Client[Operator / k6] -->|GetSensorStatus, ListAlerts| Service
```

## What is demonstrated, and where

| Capability | Where |
|---|---|
| Go | `cmd/ingest-service`, `internal/*` |
| gRPC — unary, client-streaming, and server reflection | `proto/sensormesh/v1`, `cmd/ingest-service/main.go` |
| GCP Terraform | `terraform/` — Cloud Run, Cloud SQL, Secret Manager, IAM; `validate`d, not applied |
| Rule-based anomaly detection | `internal/anomaly` — fixed thresholds + a rate-of-change rule, fully unit-tested |
| Load testing (real gRPC, not HTTP) | `loadtest/ingest_burst.js` — k6's native `k6/net/grpc` client |
| Integration testing | `test/integration/` — exercises `Ingest`, `StreamReadings`, `GetSensorStatus`, `ListAlerts` against a live service |
| CI | `.github/workflows/ci.yml` — unit, terraform validate, Trivy, and a full integration run |

## Tech stack

| Layer | Technology |
|---|---|
| Language | Go 1.26 |
| RPC | gRPC (unary + client-streaming), protobuf, server reflection |
| Database | PostgreSQL 16 |
| IaC (target: GCP) | Terraform, `google` provider |
| Load testing | k6 (`k6/net/grpc`) |
| Containers | Docker, docker-compose |
| CI | GitHub Actions, Trivy |

## Repository structure

```
cmd/ingest-service/   gRPC server: Ingest, StreamReadings, GetSensorStatus, ListAlerts
internal/
  anomaly/             Deterministic rule engine (no DB, no gRPC — pure logic, unit-tested)
  store/               Postgres access
  config/              Environment variable loading
proto/sensormesh/v1/  gRPC service definition
gen/sensormesh/v1/    Generated Go stubs (checked in; see "Regenerating" below)
terraform/             Cloud Run / Cloud SQL / Secret Manager / IAM, validated against GCP
migrations/            Postgres schema
loadtest/               k6 gRPC scenario
test/integration/      Full-stack test (build tag `integration`)
scripts/                setup / verify / demo / load-test / teardown
```

## Running it yourself

Prerequisites: Docker, [Terraform](https://developer.hashicorp.com/terraform/install),
[k6](https://k6.io/docs/get-started/installation/), [grpcurl](https://github.com/fullstorydev/grpcurl).

```bash
scripts/setup.sh     # starts Postgres, builds and starts ingest-service
scripts/demo.sh       # unary Ingest, client-streaming StreamReadings,
                      # GetSensorStatus, ListAlerts — all via grpcurl + reflection
scripts/verify.sh     # read-only health check
scripts/load-test.sh  # runs the k6 gRPC burst scenario (see results below)
scripts/teardown.sh   # docker compose down -v
```

`scripts/demo.sh` sends a normal reading, an anomalous one (excessive
vibration), a 5-reading batch over a single `StreamReadings` call, then
queries the resulting sensor status and alerts — grpcurl needs no `.proto`
file for any of this, because `ingest-service` registers gRPC server
reflection.

## Testing

```bash
go test ./...                                       # unit, no infra required
go test -tags=integration ./test/integration/...     # requires scripts/setup.sh first
```

`internal/anomaly`'s tests cover every rule individually (excessive
vibration/tilt/strain, the rate-of-change rule within and outside its
60-second window, across different metrics so the rule doesn't
accidentally compare unrelated sensors) and in combination. The
integration test opens a real `StreamReadings` client-streaming call
against the live service, not just the unary path.

## Load test results

`loadtest/ingest_burst.js` ramps 0→50 VUs over 10s, holds for 20s, ramps
down, hitting the unary `Ingest` RPC with randomised sensors/structures/
metrics — real gRPC calls via k6's native `k6/net/grpc` client, no HTTP
proxy in front. Run against the full docker-compose stack
(`scripts/load-test.sh`):

```
checks_succeeded...: 100.00% 100080 out of 100080
grpc_req_duration..: avg=13.62ms min=497.16µs med=11.97ms max=520.1ms p(90)=21.48ms p(95)=27.49ms
iterations.........: 100080 2859.312157/s

✓ 'p(95)<300' p(95)=27.49ms
✓ 'rate<0.01' errors rate=0.00%
```

~2,859 req/s with zero failed requests and p95 under 28ms. The first
version of this script reconnected on every iteration and ran the local
ephemeral port range dry under 50 concurrent VUs (`"can't assign requested
address"`, visible in the git history) — the fix was connecting once per
VU instead of once per iteration, which is also the throughput
difference between roughly 640 req/s and roughly 2,860 req/s for the
exact same server.

## Terraform / GCP

```bash
cd terraform
terraform init
terraform validate
```

Provisions, for a real GCP project: a Cloud Run v2 service running
`ingest-service`, a private-IP-only Cloud SQL for PostgreSQL instance with
TLS enforced (`ssl_mode = "ENCRYPTED_ONLY"`), a Secret Manager secret
holding the database URL, and a dedicated service account with
access scoped to that one secret (`google_secret_manager_secret_iam_member`,
not a project-wide grant) plus the unavoidably project-level
`roles/cloudsql.client` (Cloud SQL has no resource-level IAM binding in
the provider). `terraform validate` passes with no GCP credentials; this
repository has never run `terraform apply` against a real project — see
"Limitations".

## Security decisions

- **TLS enforced on Cloud SQL.** Trivy's config scan failed on the first
  version of `main.tf` (`ipv4_enabled = false` alone doesn't enforce TLS
  for the private-IP path) before `ssl_mode = "ENCRYPTED_ONLY"` was added.
- **Secret access scoped to one secret, not the project.** The Cloud Run
  service account's `secretAccessor` grant is a
  `google_secret_manager_secret_iam_member` bound to the specific
  `database-url` secret, not a `google_project_iam_member` that would
  also grant it every other secret in the project.
- **Non-root container.** `ingest-service` runs as the `nonroot` user
  from `gcr.io/distroless/static-debian12:nonroot`.
- **Deterministic, explainable anomaly rules.** Every alert in
  `internal/anomaly` traces back to one of four fixed, named rules — no
  model whose reasoning needs separate justification when an engineer
  asks "why did this alert fire".

## Limitations and trade-offs

- **Terraform has never been applied against a real GCP project.**
  `validate`/`fmt` are clean; `plan`/`apply` need a project this repo
  doesn't have.
- **Cloud SQL is private-IP-only but the module provisions no VPC
  peering or Serverless VPC Access connector** for Cloud Run to actually
  reach it — `vpc_access` is configured on the Cloud Run service, but the
  network side (peering range, connector) isn't in scope here.
- **No dead-letter path for a reading that fails to persist.**
  `processReading` returns an error up through the RPC (the caller sees a
  failed `Ingest`/`StreamReadings` call and can retry), but there's no
  durable queue in front of Postgres the way `fin-ledger-stream`'s
  SNS/SQS pipeline has — a deliberate difference in shape, not an
  oversight, since a single gRPC-to-Postgres gateway is the more common
  real pattern at IoT-gateway scale.
- **Rules are global, not per-structure.** A real deployment needs
  different vibration/tilt/strain thresholds per structure (a pedestrian
  bridge and a 40-story tower don't share a vibration tolerance); this
  project uses one fixed set of thresholds to keep the rule engine
  readable.

## Regenerating the gRPC stubs

```bash
protoc \
  --go_out=. --go_opt=module=github.com/krischuang/structural-sensor-mesh \
  --go-grpc_out=. --go-grpc_opt=module=github.com/krischuang/structural-sensor-mesh \
  -I proto -I "$(brew --prefix protobuf)/include" \
  proto/sensormesh/v1/sensormesh.proto
```

## License

MIT — see [LICENSE](LICENSE).
