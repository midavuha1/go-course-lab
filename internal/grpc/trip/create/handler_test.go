package create_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domain "github.com/midavuha1/go-course-lab/internal/domain/trip"
	tripv1 "github.com/midavuha1/go-course-lab/internal/generated/trip/v1"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/create"
)

func validRequest() *tripv1.CreateTripRequest {
	return &tripv1.CreateTripRequest{
		UserId:     uuid.NewString(),
		DriverId:   uuid.NewString(),
		StartPoint: &tripv1.Coordinates{Latitude: 59.9, Longitude: 30.3},
		EndPoint:   &tripv1.Coordinates{Latitude: 59.93, Longitude: 30.36},
		Price:      1450,
	}
}

func validTrip() domain.Trip {
	return domain.Trip{
		ID: uuid.New(), UserID: uuid.New(), DriverID: uuid.New(),
		Start: domain.Point{Latitude: 59.9, Longitude: 30.3},
		End:   domain.Point{Latitude: 59.93, Longitude: 30.36},
		Price: 1450, Status: domain.StatusActive, StartedAt: time.Now().UTC(),
	}
}

func TestHandler_CreateTrip(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{name: "not found", err: domain.ErrTripNotFound, code: codes.NotFound},
		{name: "completed", err: domain.ErrTripCompleted, code: codes.FailedPrecondition},
		{name: "driver busy", err: domain.ErrDriverBusy, code: codes.AlreadyExists},
		{name: "internal", err: errors.New("database unavailable"), code: codes.Internal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)
			uc.EXPECT().Create(gomock.Any(), gomock.Any()).Return(domain.Trip{}, tt.err)
			_, err := create.New(uc).CreateTrip(context.Background(), validRequest())
			if status.Code(err) != tt.code {
				t.Fatalf("code = %s, want %s; err = %v", status.Code(err), tt.code, err)
			}
		})
	}
}

func TestHandler_CreateTrip_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	want := validTrip()
	uc.EXPECT().Create(gomock.Any(), gomock.Any()).Return(want, nil)
	got, err := create.New(uc).CreateTrip(context.Background(), validRequest())
	if err != nil {
		t.Fatalf("CreateTrip: %v", err)
	}
	if got.GetId() != want.ID.String() || got.GetStatus() != tripv1.TripStatus_TRIP_STATUS_ACTIVE {
		t.Fatalf("unexpected response: %v", got)
	}
}

func TestHandler_CreateTrip_InvalidArgument(t *testing.T) {
	ctrl := gomock.NewController(t)
	req := validRequest()
	req.UserId = "not-a-uuid"
	_, err := create.New(NewMockusecase(ctrl)).CreateTrip(context.Background(), req)
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %s, want InvalidArgument; err = %v", status.Code(err), err)
	}
}
