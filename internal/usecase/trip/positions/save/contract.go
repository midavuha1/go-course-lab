//go:generate go tool mockgen -source=${GOFILE} -destination=mocks_test.go -package=${GOPACKAGE}_test
package save

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
)

type (
	positionRepository interface {
		GetByIDForUpdate(ctx context.Context, id uuid.UUID) (trip.Trip, error)
		SavePosition(ctx context.Context, p trip.Position) (trip.Position, error)
		UpdateLastPosition(ctx context.Context, tripID uuid.UUID, recordedAt time.Time) error
	}

	txManager interface {
		Do(ctx context.Context, fn func(ctx context.Context) error) error
	}

	positionMetrics interface {
		PositionSaved(ctx context.Context)
	}

	pendingCanceller interface {
		Cancel(tripID uuid.UUID)
	}
)
