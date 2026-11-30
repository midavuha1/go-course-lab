package save_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	"github.com/midavuha1/go-course-lab/internal/usecase/trip/positions/save"
)

func runInTx(tx *MocktxManager) {
	tx.EXPECT().Do(gomock.Any(), gomock.Any()).DoAndReturn(
		func(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) },
	)
}

func TestUsecase_Save(t *testing.T) {
	id := uuid.New()
	errDB := errors.New("connection reset by peer")
	point := trip.Point{Latitude: 59.93, Longitude: 30.33}
	recordedAt := time.Now().UTC()

	tests := []struct {
		name        string
		setup       func(repo *MockpositionRepository, tx *MocktxManager, metrics *MockpositionMetrics, canceller *MockpendingCanceller)
		wantErr     error
		wantTripErr bool
	}{
		{
			name: "active trip accepts position",
			setup: func(repo *MockpositionRepository, tx *MocktxManager, metrics *MockpositionMetrics, canceller *MockpendingCanceller) {
				runInTx(tx)
				repo.EXPECT().GetByIDForUpdate(gomock.Any(), id).Return(trip.Trip{ID: id, Status: trip.StatusActive}, nil)
				repo.EXPECT().SavePosition(gomock.Any(), gomock.Any()).DoAndReturn(
					func(_ context.Context, p trip.Position) (trip.Position, error) {
						p.ID = 42
						return p, nil
					},
				)
				repo.EXPECT().UpdateLastPosition(gomock.Any(), id, recordedAt).Return(nil)
				canceller.EXPECT().Cancel(id)
				metrics.EXPECT().PositionSaved(gomock.Any())
			},
		},
		{
			name: "trip not found",
			setup: func(repo *MockpositionRepository, tx *MocktxManager, _ *MockpositionMetrics, _ *MockpendingCanceller) {
				runInTx(tx)
				repo.EXPECT().GetByIDForUpdate(gomock.Any(), id).Return(trip.Trip{}, trip.ErrTripNotFound)
			},
			wantErr: trip.ErrTripNotFound,
		},
		{
			name: "completed trip rejects position",
			setup: func(repo *MockpositionRepository, tx *MocktxManager, _ *MockpositionMetrics, _ *MockpendingCanceller) {
				runInTx(tx)
				repo.EXPECT().GetByIDForUpdate(gomock.Any(), id).Return(trip.Trip{ID: id, Status: trip.StatusCompleted}, nil)
			},
			wantErr: trip.ErrTripCompleted,
		},
		{
			name: "insert failure rolls back, cancel and metric not called",
			setup: func(repo *MockpositionRepository, tx *MocktxManager, _ *MockpositionMetrics, _ *MockpendingCanceller) {
				runInTx(tx)
				repo.EXPECT().GetByIDForUpdate(gomock.Any(), id).Return(trip.Trip{ID: id, Status: trip.StatusActive}, nil)
				repo.EXPECT().SavePosition(gomock.Any(), gomock.Any()).Return(trip.Position{}, fmt.Errorf("insert position: %w", errDB))
			},
			wantErr: errDB,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			repo := NewMockpositionRepository(ctrl)
			tx := NewMocktxManager(ctrl)
			metrics := NewMockpositionMetrics(ctrl)
			canceller := NewMockpendingCanceller(ctrl)
			tt.setup(repo, tx, metrics, canceller)

			uc := save.New(repo, tx, metrics, canceller, slog.New(slog.DiscardHandler))

			got, err := uc.Save(context.Background(), id, point, recordedAt)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if got.ID != 42 || got.TripID != id || !got.RecordedAt.Equal(recordedAt) {
				t.Fatalf("position = %+v, want id 42 trip %s", got, id)
			}
		})
	}
}

func TestUsecase_SaveInvalidCoordinates(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := save.New(
		NewMockpositionRepository(ctrl),
		NewMocktxManager(ctrl),
		NewMockpositionMetrics(ctrl),
		NewMockpendingCanceller(ctrl),
		slog.New(slog.DiscardHandler),
	)

	_, err := uc.Save(context.Background(), uuid.New(),
		trip.Point{Latitude: 91, Longitude: 30.33}, time.Now().UTC())

	var verr *trip.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v, want ValidationError", err)
	}
}
