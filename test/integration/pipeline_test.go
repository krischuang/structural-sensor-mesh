//go:build integration

// Package integration exercises the full stack: a real gRPC client
// against ingest-service, backed by real Postgres. Expects the
// docker-compose stack to already be running (scripts/setup.sh).
package integration

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	sensormeshv1 "github.com/krischuang/structural-sensor-mesh/gen/sensormesh/v1"
)

const serverAddr = "localhost:9090"

func dial(t *testing.T) sensormeshv1.SensorMeshServiceClient {
	t.Helper()
	conn, err := grpc.NewClient(serverAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("dialing ingest-service: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return sensormeshv1.NewSensorMeshServiceClient(conn)
}

func TestIngest_NormalReading_NoAnomaly(t *testing.T) {
	client := dial(t)
	sensorID := "integration-normal-" + time.Now().UTC().Format("150405.000000")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp, err := client.Ingest(ctx, &sensormeshv1.SensorReading{
		SensorId:    sensorID,
		StructureId: "integration-bridge",
		Metric:      sensormeshv1.MetricType_METRIC_TYPE_VIBRATION_MM_S,
		Value:       3.0,
	})
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	if resp.GetAnomalyDetected() {
		t.Fatalf("expected no anomaly for a normal reading, got triggered rules %v", resp.GetTriggeredRules())
	}
}

func TestIngest_ExcessiveVibration_RaisesAlert(t *testing.T) {
	client := dial(t)
	sensorID := "integration-anomaly-" + time.Now().UTC().Format("150405.000000")
	structureID := "integration-bridge-" + sensorID

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	resp, err := client.Ingest(ctx, &sensormeshv1.SensorReading{
		SensorId:    sensorID,
		StructureId: structureID,
		Metric:      sensormeshv1.MetricType_METRIC_TYPE_VIBRATION_MM_S,
		Value:       20.0,
	})
	if err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	if !resp.GetAnomalyDetected() {
		t.Fatalf("expected an anomaly for a 20mm/s vibration reading, got %+v", resp)
	}

	status, err := client.GetSensorStatus(ctx, &sensormeshv1.GetSensorStatusRequest{SensorId: sensorID})
	if err != nil {
		t.Fatalf("GetSensorStatus: %v", err)
	}
	if status.GetOpenAlertCount() != 1 {
		t.Fatalf("expected exactly 1 open alert, got %d", status.GetOpenAlertCount())
	}

	alerts, err := client.ListAlerts(ctx, &sensormeshv1.ListAlertsRequest{StructureId: structureID})
	if err != nil {
		t.Fatalf("ListAlerts: %v", err)
	}
	if len(alerts.GetAlerts()) != 1 {
		t.Fatalf("expected exactly 1 alert for structure %s, got %d", structureID, len(alerts.GetAlerts()))
	}
}

func TestStreamReadings_BatchOfReadings_SummarisesAnomalies(t *testing.T) {
	client := dial(t)
	sensorID := "integration-stream-" + time.Now().UTC().Format("150405.000000")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	stream, err := client.StreamReadings(ctx)
	if err != nil {
		t.Fatalf("opening stream: %v", err)
	}

	readings := []float64{3.0, 4.0, 25.0} // last one trips the threshold rule
	for _, v := range readings {
		if err := stream.Send(&sensormeshv1.SensorReading{
			SensorId:    sensorID,
			StructureId: "integration-bridge-stream",
			Metric:      sensormeshv1.MetricType_METRIC_TYPE_VIBRATION_MM_S,
			Value:       v,
		}); err != nil {
			t.Fatalf("sending reading: %v", err)
		}
	}

	summary, err := stream.CloseAndRecv()
	if err != nil {
		t.Fatalf("closing stream: %v", err)
	}
	if summary.GetReadingsReceived() != int32(len(readings)) {
		t.Fatalf("expected %d readings received, got %d", len(readings), summary.GetReadingsReceived())
	}
	if summary.GetAnomaliesDetected() < 1 {
		t.Fatalf("expected at least 1 anomaly (the 25mm/s reading), got %d", summary.GetAnomaliesDetected())
	}
}
