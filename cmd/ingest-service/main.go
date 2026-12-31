// ingest-service is a single gRPC server handling structural sensor
// telemetry ingestion, rule-based anomaly detection, and alert/status
// queries. Unlike fin-ledger-stream's event-driven pipeline, this is a
// deliberately simple shape: a small IoT gateway with one service in
// front of one database, which is the more common real pattern at this
// scale.
package main

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/reflection"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/krischuang/structural-sensor-mesh/internal/anomaly"
	"github.com/krischuang/structural-sensor-mesh/internal/config"
	"github.com/krischuang/structural-sensor-mesh/internal/store"

	sensormeshv1 "github.com/krischuang/structural-sensor-mesh/gen/sensormesh/v1"
)

const defaultAlertsLimit = 50

type server struct {
	sensormeshv1.UnimplementedSensorMeshServiceServer
	store *store.Store
}

func main() {
	cfg := config.Load()
	ctx := context.Background()

	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("opening store: %v", err)
	}
	defer db.Close()

	lis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		log.Fatalf("listening on %s: %v", cfg.GRPCAddr, err)
	}

	grpcServer := grpc.NewServer()
	sensormeshv1.RegisterSensorMeshServiceServer(grpcServer, &server{store: db})
	reflection.Register(grpcServer)

	log.Printf("ingest-service listening on %s", cfg.GRPCAddr)
	if err := grpcServer.Serve(lis); err != nil {
		log.Fatalf("grpc server: %v", err)
	}
}

func (s *server) Ingest(ctx context.Context, reading *sensormeshv1.SensorReading) (*sensormeshv1.IngestAck, error) {
	result, err := s.processReading(ctx, reading)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "processing reading: %v", err)
	}
	return &sensormeshv1.IngestAck{
		ReadingId:       result.readingID,
		AnomalyDetected: result.anomaly.Flagged,
		TriggeredRules:  result.anomaly.TriggeredRules,
	}, nil
}

func (s *server) StreamReadings(stream sensormeshv1.SensorMeshService_StreamReadingsServer) error {
	var received, anomalies int32
	for {
		reading, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return status.Errorf(codes.Internal, "receiving reading: %v", err)
		}

		result, err := s.processReading(stream.Context(), reading)
		if err != nil {
			return status.Errorf(codes.Internal, "processing reading: %v", err)
		}
		received++
		if result.anomaly.Flagged {
			anomalies++
		}
	}
	return stream.SendAndClose(&sensormeshv1.StreamSummary{
		ReadingsReceived:  received,
		AnomaliesDetected: anomalies,
	})
}

func (s *server) GetSensorStatus(ctx context.Context, req *sensormeshv1.GetSensorStatusRequest) (*sensormeshv1.GetSensorStatusResponse, error) {
	if req.GetSensorId() == "" {
		return nil, status.Error(codes.InvalidArgument, "sensor_id is required")
	}

	latest, err := s.store.LatestReadingForSensor(ctx, req.GetSensorId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "fetching latest reading: %v", err)
	}
	if latest == nil {
		return nil, status.Errorf(codes.NotFound, "no readings for sensor %s", req.GetSensorId())
	}

	openAlerts, err := s.store.OpenAlertCount(ctx, req.GetSensorId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "counting alerts: %v", err)
	}

	return &sensormeshv1.GetSensorStatusResponse{
		SensorId:       latest.SensorID,
		StructureId:    latest.StructureID,
		LastMetric:     metricToProto(latest.Metric),
		LastValue:      latest.Value,
		LastReadingAt:  timestamppb.New(latest.RecordedAt),
		OpenAlertCount: openAlerts,
	}, nil
}

func (s *server) ListAlerts(ctx context.Context, req *sensormeshv1.ListAlertsRequest) (*sensormeshv1.ListAlertsResponse, error) {
	if req.GetStructureId() == "" {
		return nil, status.Error(codes.InvalidArgument, "structure_id is required")
	}
	limit := int(req.GetPageSize())
	if limit <= 0 {
		limit = defaultAlertsLimit
	}

	records, err := s.store.ListAlerts(ctx, req.GetStructureId(), limit)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "listing alerts: %v", err)
	}

	alerts := make([]*sensormeshv1.Alert, 0, len(records))
	for _, a := range records {
		alerts = append(alerts, &sensormeshv1.Alert{
			Id:             a.ID,
			SensorId:       a.SensorID,
			StructureId:    a.StructureID,
			TriggeredRules: a.TriggeredRules,
			Value:          a.Value,
			CreatedAt:      timestamppb.New(a.CreatedAt),
		})
	}
	return &sensormeshv1.ListAlertsResponse{Alerts: alerts}, nil
}

type processResult struct {
	readingID string
	anomaly   anomaly.Result
}

// processReading is the single code path both Ingest and StreamReadings
// use: look up the sensor's previous reading, evaluate the anomaly
// rules, persist the reading, and raise an alert if flagged.
func (s *server) processReading(ctx context.Context, reading *sensormeshv1.SensorReading) (processResult, error) {
	recordedAt := time.Now().UTC()
	if reading.GetRecordedAt() != nil {
		recordedAt = reading.GetRecordedAt().AsTime()
	}

	previous, err := s.store.LatestReadingForSensor(ctx, reading.GetSensorId())
	if err != nil {
		return processResult{}, err
	}

	current := anomaly.Reading{
		SensorID:    reading.GetSensorId(),
		StructureID: reading.GetStructureId(),
		Metric:      metricFromProto(reading.GetMetric()),
		Value:       reading.GetValue(),
		RecordedAt:  recordedAt,
	}

	var history anomaly.History
	if previous != nil {
		history.PreviousReading = &anomaly.Reading{
			SensorID:    previous.SensorID,
			StructureID: previous.StructureID,
			Metric:      anomaly.Metric(previous.Metric),
			Value:       previous.Value,
			RecordedAt:  previous.RecordedAt,
		}
	}

	result := anomaly.Evaluate(current, history)
	readingID := uuid.NewString()

	if err := s.store.InsertReading(ctx, store.ReadingRecord{
		ID:             readingID,
		SensorID:       current.SensorID,
		StructureID:    current.StructureID,
		Metric:         string(current.Metric),
		Value:          current.Value,
		RecordedAt:     current.RecordedAt,
		Flagged:        result.Flagged,
		TriggeredRules: result.TriggeredRules,
	}); err != nil {
		return processResult{}, err
	}

	if result.Flagged {
		if err := s.store.InsertAlert(ctx, store.AlertRecord{
			ID:             uuid.NewString(),
			SensorID:       current.SensorID,
			StructureID:    current.StructureID,
			TriggeredRules: result.TriggeredRules,
			Value:          current.Value,
			CreatedAt:      time.Now().UTC(),
		}); err != nil {
			return processResult{}, err
		}
	}

	return processResult{readingID: readingID, anomaly: result}, nil
}
