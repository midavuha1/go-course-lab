package finish_test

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
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/finish"
)

func validTrip() domain.Trip {
	now := time.Now().UTC()
	return domain.Trip{ID: uuid.New(), UserID: uuid.New(), DriverID: uuid.New(), Status: domain.StatusCompleted, StartedAt: now.Add(-time.Hour), FinishedAt: &now}
}

func TestHandler_FinishTrip(t *testing.T) {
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
			uc.EXPECT().Finish(gomock.Any(), gomock.Any()).Return(domain.Trip{}, tt.err)
			req := &tripv1.FinishTripRequest{TripId: uuid.NewString()}
			_, err := finish.New(uc).FinishTrip(context.Background(), req)
			if status.Code(err) != tt.code {
				t.Fatalf("code = %s, want %s; err = %v", status.Code(err), tt.code, err)
			}
		})
	}
}

func TestHandler_FinishTrip_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	want := validTrip()
	uc.EXPECT().Finish(gomock.Any(), want.ID).Return(want, nil)
	got, err := finish.New(uc).FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: want.ID.String()})
	if err != nil {
		t.Fatalf("FinishTrip: %v", err)
	}
	if got.GetStatus() != tripv1.TripStatus_TRIP_STATUS_COMPLETED || got.GetFinishedAt() == nil {
		t.Fatalf("unexpected response: %v", got)
	}
}

func TestHandler_FinishTrip_InvalidArgument(t *testing.T) {
	ctrl := gomock.NewController(t)
	_, err := finish.New(NewMockusecase(ctrl)).FinishTrip(context.Background(), &tripv1.FinishTripRequest{TripId: "bad"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %s, want InvalidArgument; err = %v", status.Code(err), err)
	}
}
