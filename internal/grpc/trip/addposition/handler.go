//go:generate go tool mockgen -source=${GOFILE} -destination=mocks_test.go -package=${GOPACKAGE}_test
package addposition

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	tripv1 "github.com/midavuha1/go-course-lab/internal/generated/trip/v1"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/convert"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/grpcerr"
)

type usecase interface {
	Save(ctx context.Context, tripID uuid.UUID, point trip.Point, recordedAt time.Time) (trip.Position, error)
}

type Handler struct {
	uc usecase
}

func New(uc usecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	id, err := convert.TripID(req.GetTripId())
	if err != nil {
		return nil, grpcerr.Error(err)
	}
	if req.GetCoordinates() == nil {
		return nil, grpcerr.Error(&trip.ValidationError{Field: "coordinates", Reason: "is required"})
	}
	if req.GetRecordedAt() == nil {
		return nil, grpcerr.Error(&trip.ValidationError{Field: "recorded_at", Reason: "is required"})
	}
	if err := req.GetRecordedAt().CheckValid(); err != nil {
		return nil, grpcerr.Error(&trip.ValidationError{Field: "recorded_at", Reason: "must be a valid timestamp"})
	}
	pos, err := h.uc.Save(ctx, id, convert.PointFromProto(req.GetCoordinates()), req.GetRecordedAt().AsTime())
	if err != nil {
		return nil, grpcerr.Error(err)
	}
	return convert.PositionToProto(pos), nil
}
