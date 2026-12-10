package listpositions_test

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
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/listpositions"
)

func TestHandler_ListPositions(t *testing.T) {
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
			uc.EXPECT().List(gomock.Any(), gomock.Any()).Return(nil, tt.err)
			req := &tripv1.ListPositionsRequest{TripId: uuid.NewString()}
			_, err := listpositions.New(uc).ListPositions(context.Background(), req)
			if status.Code(err) != tt.code {
				t.Fatalf("code = %s, want %s; err = %v", status.Code(err), tt.code, err)
			}
		})
	}
}

func TestHandler_ListPositions_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	tripID := uuid.New()
	positions := []domain.Position{{ID: 1, TripID: tripID, RecordedAt: time.Now().UTC()}, {ID: 2, TripID: tripID, RecordedAt: time.Now().UTC()}}
	uc.EXPECT().List(gomock.Any(), tripID).Return(positions, nil)
	got, err := listpositions.New(uc).ListPositions(context.Background(), &tripv1.ListPositionsRequest{TripId: tripID.String()})
	if err != nil {
		t.Fatalf("ListPositions: %v", err)
	}
	if len(got.GetPositions()) != 2 || got.GetPositions()[0].GetId() != 1 || got.GetPositions()[1].GetId() != 2 {
		t.Fatalf("unexpected response: %v", got)
	}
}

func TestHandler_ListPositions_InvalidArgument(t *testing.T) {
	ctrl := gomock.NewController(t)
	_, err := listpositions.New(NewMockusecase(ctrl)).ListPositions(context.Background(), &tripv1.ListPositionsRequest{TripId: "bad"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %s, want InvalidArgument; err = %v", status.Code(err), err)
	}
}
