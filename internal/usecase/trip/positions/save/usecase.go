package save

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
)

type Usecase struct {
	repo      positionRepository
	tx        txManager
	metrics   positionMetrics
	canceller pendingCanceller
	logger    *slog.Logger
}

func New(repo positionRepository, tx txManager, metrics positionMetrics, canceller pendingCanceller, logger *slog.Logger) *Usecase {
	return &Usecase{repo: repo, tx: tx, metrics: metrics, canceller: canceller, logger: logger}
}

func (u *Usecase) Save(ctx context.Context, tripID uuid.UUID, point trip.Point, recordedAt time.Time) (trip.Position, error) {
	pos, err := trip.NewPosition(tripID, point, recordedAt, time.Now().UTC())
	if err != nil {
		return trip.Position{}, fmt.Errorf("new position: %w", err)
	}

	err = u.tx.Do(ctx, func(ctx context.Context) error {
		t, err := u.repo.GetByIDForUpdate(ctx, tripID)
		if err != nil {
			return fmt.Errorf("get trip: %w", err)
		}
		if t.Status != trip.StatusActive {
			return trip.ErrTripCompleted
		}
		if pos, err = u.repo.SavePosition(ctx, pos); err != nil {
			return fmt.Errorf("insert position: %w", err)
		}
		if err := u.repo.UpdateLastPosition(ctx, tripID, pos.RecordedAt); err != nil {
			return fmt.Errorf("update last position: %w", err)
		}
		return nil
	})
	if err != nil {
		return trip.Position{}, err
	}

	u.canceller.Cancel(tripID)
	u.metrics.PositionSaved(ctx)
	u.logger.InfoContext(ctx, "position saved",
		slog.String("trip_id", tripID.String()),
		slog.Int64("position_id", pos.ID),
	)
	return pos, nil
}
