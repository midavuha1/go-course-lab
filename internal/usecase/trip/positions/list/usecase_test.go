package list_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	"github.com/midavuha1/go-course-lab/internal/usecase/trip/positions/list"
)

func TestUsecase_List(t *testing.T) {
	id := uuid.New()
	errDB := errors.New("connection reset by peer")
	want := []trip.Position{
		{ID: 1, TripID: id, Point: trip.Point{Latitude: 59.93, Longitude: 30.33}, RecordedAt: time.Now().UTC()},
	}

	tests := []struct {
		name    string
		setup   func(repo *MockpositionRepository)
		wantErr error
	}{
		{
			name: "route returned",
			setup: func(repo *MockpositionRepository) {
				repo.EXPECT().GetByID(gomock.Any(), id).Return(trip.Trip{ID: id}, nil)
				repo.EXPECT().ListPositions(gomock.Any(), id).Return(want, nil)
			},
		},
		{
			name: "trip not found",
			setup: func(repo *MockpositionRepository) {
				repo.EXPECT().GetByID(gomock.Any(), id).Return(trip.Trip{}, trip.ErrTripNotFound)
			},
			wantErr: trip.ErrTripNotFound,
		},
		{
			name: "repository failure is returned wrapped",
			setup: func(repo *MockpositionRepository) {
				repo.EXPECT().GetByID(gomock.Any(), id).Return(trip.Trip{ID: id}, nil)
				repo.EXPECT().ListPositions(gomock.Any(), id).Return(nil, errDB)
			},
			wantErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := NewMockpositionRepository(gomock.NewController(t))
			tt.setup(repo)

			got, err := list.New(repo).List(context.Background(), id)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if len(got) != 1 || got[0].ID != want[0].ID {
				t.Fatalf("positions = %+v, want %+v", got, want)
			}
		})
	}
}
