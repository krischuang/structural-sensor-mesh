#!/usr/bin/env bash
# Starts Postgres, then builds and starts the gRPC ingest service.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

echo "==> Starting Postgres"
docker compose up -d postgres
until [ "$(docker compose ps -q postgres | xargs docker inspect -f '{{.State.Health.Status}}')" = "healthy" ]; do sleep 1; done

echo "==> Building and starting ingest-service"
docker compose up -d --build ingest-service

echo "==> Waiting for gRPC to respond"
until grpcurl -plaintext localhost:9090 list >/dev/null 2>&1; do sleep 1; done

echo "==> Ready. ingest-service (gRPC) on :9090"
echo "    Try: scripts/demo.sh"
