// Package store is the Postgres access layer for sensor readings and
// the alerts the anomaly package raises against them.
package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func Open(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connecting to postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("pinging postgres: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

type ReadingRecord struct {
	ID             string
	SensorID       string
	StructureID    string
	Metric         string
	Value          float64
	RecordedAt     time.Time
	Flagged        bool
	TriggeredRules []string
}

func (s *Store) InsertReading(ctx context.Context, r ReadingRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO readings (id, sensor_id, structure_id, metric, value, recorded_at, flagged, triggered_rules)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (id) DO NOTHING
	`, r.ID, r.SensorID, r.StructureID, r.Metric, r.Value, r.RecordedAt, r.Flagged, r.TriggeredRules)
	if err != nil {
		return fmt.Errorf("inserting reading %s: %w", r.ID, err)
	}
	return nil
}

// LatestReadingForSensor returns the most recent reading for sensorID,
// regardless of metric, or nil if the sensor has never reported. Used
// by the anomaly package's rate-of-change rule.
func (s *Store) LatestReadingForSensor(ctx context.Context, sensorID string) (*ReadingRecord, error) {
	var r ReadingRecord
	err := s.pool.QueryRow(ctx, `
		SELECT id, sensor_id, structure_id, metric, value, recorded_at, flagged, triggered_rules
		FROM readings WHERE sensor_id = $1 ORDER BY recorded_at DESC LIMIT 1
	`, sensorID).Scan(&r.ID, &r.SensorID, &r.StructureID, &r.Metric, &r.Value, &r.RecordedAt, &r.Flagged, &r.TriggeredRules)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("querying latest reading for %s: %w", sensorID, err)
	}
	return &r, nil
}

func (s *Store) OpenAlertCount(ctx context.Context, sensorID string) (int32, error) {
	var count int32
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM alerts WHERE sensor_id = $1`, sensorID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("counting alerts for %s: %w", sensorID, err)
	}
	return count, nil
}

type AlertRecord struct {
	ID             string
	SensorID       string
	StructureID    string
	TriggeredRules []string
	Value          float64
	CreatedAt      time.Time
}

func (s *Store) InsertAlert(ctx context.Context, a AlertRecord) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO alerts (id, sensor_id, structure_id, triggered_rules, value, created_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (id) DO NOTHING
	`, a.ID, a.SensorID, a.StructureID, a.TriggeredRules, a.Value, a.CreatedAt)
	if err != nil {
		return fmt.Errorf("inserting alert for sensor %s: %w", a.SensorID, err)
	}
	return nil
}

func (s *Store) ListAlerts(ctx context.Context, structureID string, limit int) ([]AlertRecord, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, sensor_id, structure_id, triggered_rules, value, created_at
		FROM alerts WHERE structure_id = $1 ORDER BY created_at DESC LIMIT $2
	`, structureID, limit)
	if err != nil {
		return nil, fmt.Errorf("listing alerts for %s: %w", structureID, err)
	}
	defer rows.Close()

	var out []AlertRecord
	for rows.Next() {
		var a AlertRecord
		if err := rows.Scan(&a.ID, &a.SensorID, &a.StructureID, &a.TriggeredRules, &a.Value, &a.CreatedAt); err != nil {
			return nil, fmt.Errorf("scanning alert row: %w", err)
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
