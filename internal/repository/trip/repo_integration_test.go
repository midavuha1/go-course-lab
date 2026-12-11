//go:build integration

package trip_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/midavuha1/go-course-lab/internal/config"
	domain "github.com/midavuha1/go-course-lab/internal/domain/trip"
	"github.com/midavuha1/go-course-lab/internal/infra/postgres"
	"github.com/midavuha1/go-course-lab/internal/infra/postgres/transaction"
	triprepo "github.com/midavuha1/go-course-lab/internal/repository/trip"
)

type env struct {
	pool *pgxpool.Pool
	tx   *transaction.Manager
	repo *triprepo.Repository
}

func setup(t *testing.T) env {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Fatal("DATABASE_URL is empty: run via make test-integration")
	}
	cfg := config.Config{
		DatabaseURL:             url,
		DatabaseMaxConns:        4,
		DatabaseMaxConnLifetime: time.Minute,
		DatabaseConnectTimeout:  5 * time.Second,
	}
	pool, err := postgres.NewPool(context.Background(), cfg, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)

	tx := transaction.New(pool)
	return env{pool: pool, tx: tx, repo: triprepo.New(tx, 3*time.Second)}
}

func newTrip(t *testing.T, e env) domain.Trip {
	t.Helper()
	tr, err := domain.New(uuid.New(), uuid.New(), uuid.New(),
		domain.Point{Latitude: 59.9, Longitude: 30.3}, domain.Point{Latitude: 59.93, Longitude: 30.36},
		1450, time.Now().UTC())
	if err != nil {
		t.Fatalf("domain.New: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "DELETE FROM trips WHERE id = $1", tr.ID)
	})
	return tr
}

func TestRepository_CreateAndGet(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tr := newTrip(t, e)

	if err := e.repo.Create(ctx, tr); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := e.repo.GetByID(ctx, tr.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.DriverID != tr.DriverID || got.Status != domain.StatusActive || got.Price != tr.Price {
		t.Fatalf("got %+v, want %+v", got, tr)
	}
}

func TestRepository_DriverBusy(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	first := newTrip(t, e)
	second := newTrip(t, e)
	second.DriverID = first.DriverID

	if err := e.repo.Create(ctx, first); err != nil {
		t.Fatalf("first Create: %v", err)
	}
	if err := e.repo.Create(ctx, second); !errors.Is(err, domain.ErrDriverBusy) {
		t.Fatalf("second Create err = %v, want ErrDriverBusy", err)
	}
}

func TestRepository_GetNotFound(t *testing.T) {
	e := setup(t)
	if _, err := e.repo.GetByID(context.Background(), uuid.New()); !errors.Is(err, domain.ErrTripNotFound) {
		t.Fatalf("err = %v, want ErrTripNotFound", err)
	}
}

func TestTransaction_RollbackBothInserts(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tr := newTrip(t, e)

	var inTx domain.Trip
	err := e.tx.Do(ctx, func(ctx context.Context) error {
		if err := e.repo.Create(ctx, tr); err != nil {
			return err
		}
		var err error
		if inTx, err = e.repo.GetByID(ctx, tr.ID); err != nil {
			return fmt.Errorf("trip must be visible inside tx: %w", err)
		}
		return e.repo.AddStatusHistory(ctx, tr.ID, nil, domain.Status("bogus"), "must fail")
	})

	if inTx.ID != tr.ID {
		t.Fatalf("first insert did not happen inside tx: %+v", inTx)
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("err = %v, want *pgconn.PgError", err)
	}
	if pgErr.Code != "23514" {
		t.Fatalf("pg code = %s, want 23514 (check_violation)", pgErr.Code)
	}
	if pgErr.ConstraintName != "trip_status_history_to_status_check" {
		t.Fatalf("constraint = %s, want trip_status_history_to_status_check", pgErr.ConstraintName)
	}

	if _, err := e.repo.GetByID(ctx, tr.ID); !errors.Is(err, domain.ErrTripNotFound) {
		t.Fatalf("trip must be rolled back, GetByID err = %v", err)
	}
	var n int
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM trip_status_history WHERE trip_id = $1", tr.ID).Scan(&n); err != nil {
		t.Fatalf("count history: %v", err)
	}
	if n != 0 {
		t.Fatalf("history rows = %d, want 0", n)
	}
}

func containsTrip(trips []domain.Trip, id uuid.UUID) bool {
	for _, tr := range trips {
		if tr.ID == id {
			return true
		}
	}
	return false
}

func TestRepository_ListStale(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	now := time.Now().UTC()

	stale := newTrip(t, e)
	stale.StartedAt = now.Add(-2 * time.Hour)
	if err := e.repo.Create(ctx, stale); err != nil {
		t.Fatalf("create stale: %v", err)
	}

	fresh := newTrip(t, e)
	if err := e.repo.Create(ctx, fresh); err != nil {
		t.Fatalf("create fresh: %v", err)
	}

	withFreshPosition := newTrip(t, e)
	withFreshPosition.StartedAt = now.Add(-2 * time.Hour)
	if err := e.repo.Create(ctx, withFreshPosition); err != nil {
		t.Fatalf("create withFreshPosition: %v", err)
	}
	if err := e.repo.UpdateLastPosition(ctx, withFreshPosition.ID, now); err != nil {
		t.Fatalf("UpdateLastPosition: %v", err)
	}

	completed := newTrip(t, e)
	completed.StartedAt = now.Add(-2 * time.Hour)
	if err := e.repo.Create(ctx, completed); err != nil {
		t.Fatalf("create completed: %v", err)
	}
	if err := completed.Finish(now); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if err := e.repo.Update(ctx, completed); err != nil {
		t.Fatalf("update completed: %v", err)
	}

	got, err := e.repo.ListStale(ctx, time.Hour)
	if err != nil {
		t.Fatalf("ListStale: %v", err)
	}
	if !containsTrip(got, stale.ID) {
		t.Fatalf("stale trip %s must be listed", stale.ID)
	}
	for _, id := range []uuid.UUID{fresh.ID, withFreshPosition.ID, completed.ID} {
		if containsTrip(got, id) {
			t.Fatalf("trip %s must not be listed as stale", id)
		}
	}
}

func TestRepository_SavePositionOutOfOrder(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tr := newTrip(t, e)
	if err := e.repo.Create(ctx, tr); err != nil {
		t.Fatalf("Create: %v", err)
	}

	t1 := time.Now().UTC().Add(-time.Minute).Truncate(time.Microsecond)
	t0 := t1.Add(-5 * time.Minute)

	p1, err := domain.NewPosition(tr.ID, domain.Point{Latitude: 59.91, Longitude: 30.31}, t1, time.Now().UTC())
	if err != nil {
		t.Fatalf("NewPosition t1: %v", err)
	}
	if _, err := e.repo.SavePosition(ctx, p1); err != nil {
		t.Fatalf("SavePosition t1: %v", err)
	}
	if err := e.repo.UpdateLastPosition(ctx, tr.ID, t1); err != nil {
		t.Fatalf("UpdateLastPosition t1: %v", err)
	}

	p0, err := domain.NewPosition(tr.ID, domain.Point{Latitude: 59.90, Longitude: 30.30}, t0, time.Now().UTC())
	if err != nil {
		t.Fatalf("NewPosition t0: %v", err)
	}
	if _, err := e.repo.SavePosition(ctx, p0); err != nil {
		t.Fatalf("SavePosition t0: %v", err)
	}
	if err := e.repo.UpdateLastPosition(ctx, tr.ID, t0); err != nil {
		t.Fatalf("UpdateLastPosition t0: %v", err)
	}

	got, err := e.repo.GetByID(ctx, tr.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.LastPositionAt == nil {
		t.Fatal("LastPositionAt is nil")
	}
	if !t1.Equal(*got.LastPositionAt) {
		t.Fatalf("LastPositionAt = %v, want %v (GREATEST must keep the newest)", *got.LastPositionAt, t1)
	}

	positions, err := e.repo.ListPositions(ctx, tr.ID)
	if err != nil {
		t.Fatalf("ListPositions: %v", err)
	}
	if len(positions) != 2 {
		t.Fatalf("positions = %d, want 2", len(positions))
	}
	if !positions[0].RecordedAt.Equal(t0) || !positions[1].RecordedAt.Equal(t1) {
		t.Fatalf("positions out of order: %v, %v", positions[0].RecordedAt, positions[1].RecordedAt)
	}
}

func TestTransaction_PositionRollback(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tr := newTrip(t, e)
	if err := e.repo.Create(ctx, tr); err != nil {
		t.Fatalf("Create: %v", err)
	}

	pos, err := domain.NewPosition(tr.ID, domain.Point{Latitude: 59.91, Longitude: 30.31},
		time.Now().UTC(), time.Now().UTC())
	if err != nil {
		t.Fatalf("NewPosition: %v", err)
	}

	err = e.tx.Do(ctx, func(ctx context.Context) error {
		if _, err := e.repo.SavePosition(ctx, pos); err != nil {
			return err
		}
		if err := e.repo.UpdateLastPosition(ctx, tr.ID, pos.RecordedAt); err != nil {
			return err
		}
		return e.repo.AddStatusHistory(ctx, tr.ID, nil, domain.Status("bogus"), "must fail")
	})

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("err = %v, want *pgconn.PgError", err)
	}
	if pgErr.Code != "23514" {
		t.Fatalf("pg code = %s, want 23514 (check_violation)", pgErr.Code)
	}
	if pgErr.ConstraintName != "trip_status_history_to_status_check" {
		t.Fatalf("constraint = %s, want trip_status_history_to_status_check", pgErr.ConstraintName)
	}

	got, err := e.repo.GetByID(ctx, tr.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if got.LastPositionAt != nil {
		t.Fatalf("LastPositionAt = %v, want nil after rollback", *got.LastPositionAt)
	}
	var n int
	if err := e.pool.QueryRow(ctx, "SELECT count(*) FROM trip_positions WHERE trip_id = $1", tr.ID).Scan(&n); err != nil {
		t.Fatalf("count positions: %v", err)
	}
	if n != 0 {
		t.Fatalf("position rows = %d, want 0 after rollback", n)
	}
}

func TestRepository_ProcessedCommands(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	tr := newTrip(t, e)
	if err := e.repo.Create(ctx, tr); err != nil {
		t.Fatalf("Create: %v", err)
	}
	commandID := uuid.New()

	exists, err := e.repo.CommandExists(ctx, commandID)
	if err != nil || exists {
		t.Fatalf("CommandExists before insert = %v, %v; want false, nil", exists, err)
	}
	inserted, err := e.repo.InsertProcessedCommand(ctx, commandID, tr.ID)
	if err != nil || !inserted {
		t.Fatalf("first InsertProcessedCommand = %v, %v; want true, nil", inserted, err)
	}
	exists, err = e.repo.CommandExists(ctx, commandID)
	if err != nil || !exists {
		t.Fatalf("CommandExists after insert = %v, %v; want true, nil", exists, err)
	}
	inserted, err = e.repo.InsertProcessedCommand(ctx, commandID, tr.ID)
	if err != nil || inserted {
		t.Fatalf("duplicate InsertProcessedCommand = %v, %v; want false, nil", inserted, err)
	}
}

func TestTransaction_ProcessedCommandConflictRollsBackTrip(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	first := newTrip(t, e)
	second := newTrip(t, e)
	if err := e.repo.Create(ctx, first); err != nil {
		t.Fatalf("create first trip: %v", err)
	}
	commandID := uuid.New()
	inserted, err := e.repo.InsertProcessedCommand(ctx, commandID, first.ID)
	if err != nil || !inserted {
		t.Fatalf("insert command: %v, %v", inserted, err)
	}

	wantErr := errors.New("duplicate command: rollback")
	err = e.tx.Do(ctx, func(ctx context.Context) error {
		if err := e.repo.Create(ctx, second); err != nil {
			return err
		}
		inserted, err := e.repo.InsertProcessedCommand(ctx, commandID, second.ID)
		if err != nil {
			return err
		}
		if !inserted {
			return wantErr
		}
		return nil
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("transaction err = %v, want %v", err, wantErr)
	}
	if _, err := e.repo.GetByID(ctx, second.ID); !errors.Is(err, domain.ErrTripNotFound) {
		t.Fatalf("second trip must be rolled back, err = %v", err)
	}
	var tripID uuid.UUID
	if err := e.pool.QueryRow(ctx, "SELECT trip_id FROM processed_commands WHERE command_id = $1", commandID).Scan(&tripID); err != nil {
		t.Fatalf("read processed command: %v", err)
	}
	if tripID != first.ID {
		t.Fatalf("processed command trip_id = %s, want original %s", tripID, first.ID)
	}
}
