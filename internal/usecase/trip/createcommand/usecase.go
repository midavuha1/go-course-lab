//go:generate go tool mockgen -source=${GOFILE} -destination=mocks_test.go -package=${GOPACKAGE}_test
package createcommand

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	"github.com/midavuha1/go-course-lab/internal/model"
)

var errDuplicateCommand = errors.New("command already processed concurrently")

type (
	tripRepository interface {
		CommandExists(ctx context.Context, commandID uuid.UUID) (bool, error)
		Create(ctx context.Context, t trip.Trip) error
		AddStatusHistory(ctx context.Context, tripID uuid.UUID, from *trip.Status, to trip.Status, reason string) error
		InsertProcessedCommand(ctx context.Context, commandID, tripID uuid.UUID) (bool, error)
	}

	txManager interface {
		Do(ctx context.Context, fn func(ctx context.Context) error) error
	}
)

type Usecase struct {
	repo tripRepository
	tx   txManager
}

func New(repo tripRepository, tx txManager) *Usecase {
	return &Usecase{repo: repo, tx: tx}
}

func (u *Usecase) Create(ctx context.Context, commandID uuid.UUID, in model.CreateTripInput) (bool, error) {
	t, err := trip.New(uuid.New(), in.UserID, in.DriverID, in.Start, in.End, in.Price, time.Now().UTC())
	if err != nil {
		return false, fmt.Errorf("new trip: %w", err)
	}

	duplicate := false
	err = u.tx.Do(ctx, func(ctx context.Context) error {
		exists, err := u.repo.CommandExists(ctx, commandID)
		if err != nil {
			return fmt.Errorf("check processed command: %w", err)
		}
		if exists {
			duplicate = true
			return nil
		}

		if err := u.repo.Create(ctx, t); err != nil {
			return fmt.Errorf("save trip: %w", err)
		}
		if err := u.repo.AddStatusHistory(ctx, t.ID, nil, trip.StatusActive, trip.ReasonCreated); err != nil {
			return fmt.Errorf("save status history: %w", err)
		}

		inserted, err := u.repo.InsertProcessedCommand(ctx, commandID, t.ID)
		if err != nil {
			return fmt.Errorf("save processed command: %w", err)
		}
		if !inserted {
			return errDuplicateCommand
		}
		return nil
	})
	if errors.Is(err, errDuplicateCommand) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("create trip from command: %w", err)
	}
	return !duplicate, nil
}
