package get_test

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
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/get"
)

func validTrip() domain.Trip {
	return domain.Trip{ID: uuid.New(), UserID: uuid.New(), DriverID: uuid.New(), Status: domain.StatusActive, StartedAt: time.Now().UTC()}
}

func TestHandler_GetTrip(t *testing.T) {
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
			uc.EXPECT().Get(gomock.Any(), gomock.Any()).Return(domain.Trip{}, tt.err)
			req := &tripv1.GetTripRequest{TripId: uuid.NewString()}
			_, err := get.New(uc).GetTrip(context.Background(), req)
			if status.Code(err) != tt.code {
				t.Fatalf("code = %s, want %s; err = %v", status.Code(err), tt.code, err)
			}
		})
	}
}

func TestHandler_GetTrip_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	want := validTrip()
	uc.EXPECT().Get(gomock.Any(), want.ID).Return(want, nil)
	got, err := get.New(uc).GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: want.ID.String()})
	if err != nil {
		t.Fatalf("GetTrip: %v", err)
	}
	if got.GetId() != want.ID.String() {
		t.Fatalf("id = %s, want %s", got.GetId(), want.ID)
	}
}

func TestHandler_GetTrip_InvalidArgument(t *testing.T) {
	ctrl := gomock.NewController(t)
	_, err := get.New(NewMockusecase(ctrl)).GetTrip(context.Background(), &tripv1.GetTripRequest{TripId: "bad"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %s, want InvalidArgument; err = %v", status.Code(err), err)
	}
}
