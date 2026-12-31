#!/usr/bin/env bash
# Sends a normal reading and an anomalous one via the unary Ingest RPC,
# then streams a batch of readings in one client-streaming call, then
# queries sensor status and the resulting alert via gRPC. Uses server
# reflection (no .proto file needed on the client side).
set -euo pipefail
cd "$(dirname "${BASH_SOURCE[0]}")/.."

echo "==> Ingest: a normal vibration reading for sensor-1 on bridge-7 (expect no anomaly)"
grpcurl -plaintext -d '{"sensor_id":"sensor-1","structure_id":"bridge-7","metric":"METRIC_TYPE_VIBRATION_MM_S","value":4.0}' \
  localhost:9090 sensormesh.v1.SensorMeshService/Ingest

echo "==> Ingest: an excessive vibration reading for sensor-1 (expect anomaly_detected=true)"
grpcurl -plaintext -d '{"sensor_id":"sensor-1","structure_id":"bridge-7","metric":"METRIC_TYPE_VIBRATION_MM_S","value":22.0}' \
  localhost:9090 sensormesh.v1.SensorMeshService/Ingest

echo "==> StreamReadings: a batch of 5 readings from a gateway in one call"
{
  echo '{"sensor_id":"sensor-2","structure_id":"bridge-7","metric":"METRIC_TYPE_TILT_DEGREES","value":0.5}'
  echo '{"sensor_id":"sensor-2","structure_id":"bridge-7","metric":"METRIC_TYPE_TILT_DEGREES","value":0.6}'
  echo '{"sensor_id":"sensor-2","structure_id":"bridge-7","metric":"METRIC_TYPE_TILT_DEGREES","value":2.8}'
  echo '{"sensor_id":"sensor-3","structure_id":"bridge-7","metric":"METRIC_TYPE_STRAIN_MICROSTRAIN","value":1200}'
  echo '{"sensor_id":"sensor-3","structure_id":"bridge-7","metric":"METRIC_TYPE_STRAIN_MICROSTRAIN","value":2600}'
} | grpcurl -plaintext -d @ localhost:9090 sensormesh.v1.SensorMeshService/StreamReadings

echo "==> GetSensorStatus for sensor-1"
grpcurl -plaintext -d '{"sensor_id":"sensor-1"}' localhost:9090 sensormesh.v1.SensorMeshService/GetSensorStatus

echo "==> ListAlerts for bridge-7"
grpcurl -plaintext -d '{"structure_id":"bridge-7"}' localhost:9090 sensormesh.v1.SensorMeshService/ListAlerts
