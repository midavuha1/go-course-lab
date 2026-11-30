//go:generate go tool mockgen -source=${GOFILE} -destination=mocks_test.go -package=${GOPACKAGE}_test
package list

import (
	"context"

	"github.com/google/uuid"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
)

type positionRepository interface {
	GetByID(ctx context.Context, id uuid.UUID) (trip.Trip, error)
	ListPositions(ctx context.Context, tripID uuid.UUID) ([]trip.Position, error)
}
