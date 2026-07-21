package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/otaviotemoteo/smarthome/apps/backend/internal/model"
)

// ErrDeviceNotFound is returned when an id matches no row; HTTP handlers
// translate it into a 404.
var ErrDeviceNotFound = errors.New("device not found")

// deviceColumns is the SELECT list shared by every query so all scans stay in sync.
const deviceColumns = "id, room, device, state, updated_at"

// Store is the data-access layer: the only code that runs SQL against Postgres.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore wraps an already-connected pool (see Connect in db.go).
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping reports whether the database is reachable — used by the health endpoint.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// GetAllDevices returns every device's current state, ordered for a stable UI.
func (s *Store) GetAllDevices(ctx context.Context) ([]model.DeviceState, error) {
	rows, err := s.pool.Query(ctx,
		"SELECT "+deviceColumns+" FROM device_states ORDER BY room, device")
	if err != nil {
		return nil, fmt.Errorf("query devices: %w", err)
	}
	defer rows.Close()

	// Initialized (not nil) so an empty table serializes as [] instead of null.
	devices := []model.DeviceState{}
	for rows.Next() {
		var d model.DeviceState
		if err := rows.Scan(&d.ID, &d.Room, &d.Device, &d.State, &d.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan device: %w", err)
		}
		devices = append(devices, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate devices: %w", err)
	}
	return devices, nil
}

// GetDeviceByID returns one device or ErrDeviceNotFound.
func (s *Store) GetDeviceByID(ctx context.Context, id int) (model.DeviceState, error) {
	var d model.DeviceState
	err := s.pool.QueryRow(ctx,
		"SELECT "+deviceColumns+" FROM device_states WHERE id = @id",
		pgx.NamedArgs{"id": id},
	).Scan(&d.ID, &d.Room, &d.Device, &d.State, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return model.DeviceState{}, ErrDeviceNotFound
	}
	if err != nil {
		return model.DeviceState{}, fmt.Errorf("query device %d: %w", id, err)
	}
	return d, nil
}

// UpsertDeviceState stores a confirmed state for (room, device): it updates the
// existing row or inserts one the first time a device reports, and returns the
// stored row (with id and updated_at) for broadcasting.
//
// The schema intentionally matches the README and has no UNIQUE(room, device)
// constraint, so this is a manual update-then-insert instead of ON CONFLICT.
// TODO: consider adding UNIQUE(room, device) to schema.sql — it would allow a
// native upsert and close the small race where two concurrent first reports of
// a brand-new device could insert twice.
func (s *Store) UpsertDeviceState(ctx context.Context, room, device, state string) (model.DeviceState, error) {
	args := pgx.NamedArgs{"room": room, "device": device, "state": state}

	var d model.DeviceState
	err := s.pool.QueryRow(ctx, `
		UPDATE device_states
		SET state = @state, updated_at = NOW()
		WHERE room = @room AND device = @device
		RETURNING `+deviceColumns, args,
	).Scan(&d.ID, &d.Room, &d.Device, &d.State, &d.UpdatedAt)
	if err == nil {
		return d, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return model.DeviceState{}, fmt.Errorf("update device state: %w", err)
	}

	// No row updated → first time this device reports: insert it.
	err = s.pool.QueryRow(ctx, `
		INSERT INTO device_states (room, device, state)
		VALUES (@room, @device, @state)
		RETURNING `+deviceColumns, args,
	).Scan(&d.ID, &d.Room, &d.Device, &d.State, &d.UpdatedAt)
	if err != nil {
		return model.DeviceState{}, fmt.Errorf("insert device state: %w", err)
	}
	return d, nil
}
