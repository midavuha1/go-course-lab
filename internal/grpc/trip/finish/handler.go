//go:generate go tool mockgen -source=${GOFILE} -destination=mocks_test.go -package=${GOPACKAGE}_test
package finish

import (
	"context"

	"github.com/google/uuid"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	tripv1 "github.com/midavuha1/go-course-lab/internal/generated/trip/v1"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/convert"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/grpcerr"
)

type usecase interface {
	Finish(ctx context.Context, id uuid.UUID) (trip.Trip, error)
}

type Handler struct {
	uc usecase
}

func New(uc usecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	id, err := convert.TripID(req.GetTripId())
	if err != nil {
		return nil, grpcerr.Error(err)
	}
	t, err := h.uc.Finish(ctx, id)
	if err != nil {
		return nil, grpcerr.Error(err)
	}
	return convert.TripToProto(t), nil
}
