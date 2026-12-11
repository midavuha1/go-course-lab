package trip

import (
	"context"

	tripv1 "github.com/midavuha1/go-course-lab/internal/generated/trip/v1"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/addposition"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/create"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/finish"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/get"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/listpositions"
	createuc "github.com/midavuha1/go-course-lab/internal/usecase/trip/create"
	finishuc "github.com/midavuha1/go-course-lab/internal/usecase/trip/finish"
	getuc "github.com/midavuha1/go-course-lab/internal/usecase/trip/get"
	positionlistuc "github.com/midavuha1/go-course-lab/internal/usecase/trip/positions/list"
	positionsaveuc "github.com/midavuha1/go-course-lab/internal/usecase/trip/positions/save"
)

type Server struct {
	tripv1.UnimplementedTripServiceServer
	create        *create.Handler
	get           *get.Handler
	finish        *finish.Handler
	addPosition   *addposition.Handler
	listPositions *listpositions.Handler
}

func NewServer(
	createUC *createuc.Usecase,
	getUC *getuc.Usecase,
	finishUC *finishuc.Usecase,
	saveUC *positionsaveuc.Usecase,
	listUC *positionlistuc.Usecase,
) *Server {
	return &Server{
		create:        create.New(createUC),
		get:           get.New(getUC),
		finish:        finish.New(finishUC),
		addPosition:   addposition.New(saveUC),
		listPositions: listpositions.New(listUC),
	}
}

func (s *Server) CreateTrip(ctx context.Context, req *tripv1.CreateTripRequest) (*tripv1.Trip, error) {
	return s.create.CreateTrip(ctx, req)
}

func (s *Server) GetTrip(ctx context.Context, req *tripv1.GetTripRequest) (*tripv1.Trip, error) {
	return s.get.GetTrip(ctx, req)
}

func (s *Server) FinishTrip(ctx context.Context, req *tripv1.FinishTripRequest) (*tripv1.Trip, error) {
	return s.finish.FinishTrip(ctx, req)
}

func (s *Server) AddPosition(ctx context.Context, req *tripv1.AddPositionRequest) (*tripv1.Position, error) {
	return s.addPosition.AddPosition(ctx, req)
}

func (s *Server) ListPositions(ctx context.Context, req *tripv1.ListPositionsRequest) (*tripv1.ListPositionsResponse, error) {
	return s.listPositions.ListPositions(ctx, req)
}
