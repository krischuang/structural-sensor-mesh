#!/usr/bin/env bash
# Read-only health check: confirms the container is up and the gRPC
# service is reachable via server reflection.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

echo "==> Container status"
docker compose ps

echo "==> gRPC service listing (via reflection)"
grpcurl -plaintext localhost:9090 list

echo "==> gRPC call to prove the service handles requests (expect InvalidArgument)"
grpcurl -plaintext -d '{}' localhost:9090 sensormesh.v1.SensorMeshService/GetSensorStatus || true
