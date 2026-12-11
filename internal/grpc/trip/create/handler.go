//go:generate go tool mockgen -source=${GOFILE} -destination=mocks_test.go -package=${GOPACKAGE}_test
package create

import (
	"context"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	tripv1 "github.com/midavuha1/go-course-lab/internal/generated/trip/v1"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/convert"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/grpcerr"
	"github.com/midavuha1/go-course-lab/internal/model"
)

type usecase interface {
	Create(ctx context.Context, in model.CreateTripInput) (trip.Trip, error)
}

type Handler struct {
	uc usecase
}

func New(uc usecase) *Handler {
	return &Handler{uc: uc}
}

func (h *Handler) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	in, err := convert.CreateInput(req)
	if err != nil {
		return nil, grpcerr.Error(err)
	}
	t, err := h.uc.Create(ctx, in)
	if err != nil {
		return nil, grpcerr.Error(err)
	}
	return convert.TripToProto(t), nil
}
