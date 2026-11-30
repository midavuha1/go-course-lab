package trip

import (
	"context"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/google/uuid"

	domain "github.com/midavuha1/go-course-lab/internal/domain/trip"
)

const tablePositions = "trip_positions"

func (r *Repository) SavePosition(ctx context.Context, p domain.Position) (domain.Position, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	query, args, err := r.psql.Insert(tablePositions).
		Columns("trip_id", "latitude", "longitude", "recorded_at").
		Values(p.TripID, p.Point.Latitude, p.Point.Longitude, p.RecordedAt).
		Suffix("RETURNING id").
		ToSql()
	if err != nil {
		return domain.Position{}, fmt.Errorf("build insert position: %w", err)
	}

	if err := r.db.Executor(ctx).QueryRow(ctx, query, args...).Scan(&p.ID); err != nil {
		return domain.Position{}, fmt.Errorf("insert position: %w", err)
	}
	return p, nil
}

func (r *Repository) UpdateLastPosition(ctx context.Context, tripID uuid.UUID, recordedAt time.Time) error {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	query, args, err := r.psql.Update(tableTrips).
		Set("last_position_at", sq.Expr("GREATEST(COALESCE(last_position_at, '-infinity'::timestamptz), ?)", recordedAt)).
		Set("updated_at", sq.Expr("now()")).
		Where(sq.Eq{"id": tripID}).
		ToSql()
	if err != nil {
		return fmt.Errorf("build update last position: %w", err)
	}

	tag, err := r.db.Executor(ctx).Exec(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("update last position: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrTripNotFound
	}
	return nil
}

func (r *Repository) ListPositions(ctx context.Context, tripID uuid.UUID) ([]domain.Position, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	query, args, err := r.psql.Select("id", "trip_id", "latitude", "longitude", "recorded_at").
		From(tablePositions).
		Where(sq.Eq{"trip_id": tripID}).
		OrderBy("recorded_at ASC", "id ASC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build select positions: %w", err)
	}

	rows, err := r.db.Executor(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("select positions: %w", err)
	}
	defer rows.Close()

	var out []domain.Position
	for rows.Next() {
		var p domain.Position
		if err := rows.Scan(&p.ID, &p.TripID, &p.Point.Latitude, &p.Point.Longitude, &p.RecordedAt); err != nil {
			return nil, fmt.Errorf("scan position: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate positions: %w", err)
	}
	return out, nil
}

func (r *Repository) ListStale(ctx context.Context, staleAfter time.Duration) ([]domain.Trip, error) {
	ctx, cancel := r.withTimeout(ctx)
	defer cancel()

	stalePoint := "coalesce(last_position_at, started_at)"
	query, args, err := r.psql.Select(columns...).
		From(tableTrips).
		Where(sq.Eq{columnStatus: string(domain.StatusActive)}).
		Where(sq.Expr(stalePoint+" < now() - ? * interval '1 second'", staleAfter.Seconds())).
		OrderBy(stalePoint + " ASC").
		ToSql()
	if err != nil {
		return nil, fmt.Errorf("build select stale trips: %w", err)
	}

	rows, err := r.db.Executor(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("select stale trips: %w", err)
	}
	defer rows.Close()

	var out []domain.Trip
	for rows.Next() {
		t, err := scanTrip(rows)
		if err != nil {
			return nil, fmt.Errorf("scan stale trip: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate stale trips: %w", err)
	}
	return out, nil
}
