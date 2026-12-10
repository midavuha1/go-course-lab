package addposition_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	domain "github.com/midavuha1/go-course-lab/internal/domain/trip"
	tripv1 "github.com/midavuha1/go-course-lab/internal/generated/trip/v1"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/addposition"
)

func validRequest() *tripv1.AddPositionRequest {
	return &tripv1.AddPositionRequest{
		TripId: uuid.NewString(), Coordinates: &tripv1.Coordinates{Latitude: 59.9, Longitude: 30.3},
		RecordedAt: timestamppb.New(time.Now().UTC()),
	}
}

func validPosition() domain.Position {
	return domain.Position{ID: 42, TripID: uuid.New(), Point: domain.Point{Latitude: 59.9, Longitude: 30.3}, RecordedAt: time.Now().UTC()}
}

func TestHandler_AddPosition(t *testing.T) {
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
			uc.EXPECT().Save(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(domain.Position{}, tt.err)
			_, err := addposition.New(uc).AddPosition(context.Background(), validRequest())
			if status.Code(err) != tt.code {
				t.Fatalf("code = %s, want %s; err = %v", status.Code(err), tt.code, err)
			}
		})
	}
}

func TestHandler_AddPosition_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	want := validPosition()
	uc.EXPECT().Save(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(want, nil)
	got, err := addposition.New(uc).AddPosition(context.Background(), validRequest())
	if err != nil {
		t.Fatalf("AddPosition: %v", err)
	}
	if got.GetId() != want.ID || got.GetRecordedAt() == nil {
		t.Fatalf("unexpected response: %v", got)
	}
}

func TestHandler_AddPosition_InvalidArgument(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*tripv1.AddPositionRequest)
	}{
		{name: "trip id", mutate: func(r *tripv1.AddPositionRequest) { r.TripId = "bad" }},
		{name: "coordinates", mutate: func(r *tripv1.AddPositionRequest) { r.Coordinates = nil }},
		{name: "recorded at", mutate: func(r *tripv1.AddPositionRequest) { r.RecordedAt = nil }},
		{name: "invalid timestamp", mutate: func(r *tripv1.AddPositionRequest) { r.RecordedAt = &timestamppb.Timestamp{Seconds: 253402300800} }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			req := validRequest()
			tt.mutate(req)
			_, err := addposition.New(NewMockusecase(ctrl)).AddPosition(context.Background(), req)
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("code = %s, want InvalidArgument; err = %v", status.Code(err), err)
			}
		})
	}
}
