#!/usr/bin/env bash
# Runs the k6 gRPC burst scenario against ingest-service. Requires
# setup.sh to have been run first.
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/../loadtest"

k6 run ingest_burst.js
