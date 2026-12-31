// Simulates a burst of sensors reporting over the unary Ingest RPC and
// fails the run if p95 latency or the error rate crosses the
// thresholds below. Real gRPC calls, not HTTP — k6's native grpc
// client, no proxy in front of the service.
import grpc from 'k6/net/grpc';
import { check } from 'k6';
import { Rate } from 'k6/metrics';

export const errorRate = new Rate('errors');

const client = new grpc.Client();
client.load(['../proto/sensormesh/v1'], 'sensormesh.proto');

export const options = {
  scenarios: {
    burst: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: '10s', target: 50 },
        { duration: '20s', target: 50 },
        { duration: '5s', target: 0 },
      ],
    },
  },
  thresholds: {
    grpc_req_duration: ['p(95)<300'],
    errors: ['rate<0.01'],
  },
};

const STRUCTURES = ['bridge-1', 'bridge-2', 'tower-1'];
const METRICS = [
  'METRIC_TYPE_STRAIN_MICROSTRAIN',
  'METRIC_TYPE_VIBRATION_MM_S',
  'METRIC_TYPE_TILT_DEGREES',
  'METRIC_TYPE_TEMPERATURE_C',
];

export default () => {
  // Connecting once per VU, on its first iteration, instead of once
  // per iteration, avoids exhausting ephemeral ports under load — at
  // 50 VUs reconnecting every iteration, rapid connect/close cycles to
  // localhost ran the port range dry (observed directly: "can't assign
  // requested address" errors partway through an earlier version of
  // this script). k6 disallows connecting from the init context, so
  // this has to be a client.load() at module scope + a once-per-VU
  // connect() guarded by __ITER, not a top-level connect() call.
  if (__ITER === 0) {
    client.connect('localhost:9090', { plaintext: true });
  }

  const data = {
    sensorId: `loadtest-sensor-${Math.floor(Math.random() * 200)}`,
    structureId: STRUCTURES[Math.floor(Math.random() * STRUCTURES.length)],
    metric: METRICS[Math.floor(Math.random() * METRICS.length)],
    value: Math.random() * 10,
  };

  const response = client.invoke('sensormesh.v1.SensorMeshService/Ingest', data);

  const ok = check(response, {
    'status is OK': (r) => r && r.status === grpc.StatusOK,
  });
  errorRate.add(!ok);
};
