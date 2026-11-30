package get_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	"github.com/midavuha1/go-course-lab/internal/usecase/trip/get"
)

func TestUsecase_Get(t *testing.T) {
	id := uuid.New()
	errDB := errors.New("connection reset by peer")
	want := trip.Trip{ID: id, Status: trip.StatusActive, StartedAt: time.Now()}

	tests := []struct {
		name     string
		repoTrip trip.Trip
		repoErr  error
		wantErr  error
	}{
		{"trip found", want, nil, nil},
		{"trip not found", trip.Trip{}, trip.ErrTripNotFound, trip.ErrTripNotFound},
		{"repository failure is returned wrapped", trip.Trip{}, errDB, errDB},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := NewMocktripRepository(gomock.NewController(t))
			repo.EXPECT().GetByID(gomock.Any(), id).Return(tt.repoTrip, tt.repoErr)

			got, err := get.New(repo).Get(context.Background(), id)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				if got != (trip.Trip{}) {
					t.Fatalf("trip on error = %+v, want zero value", got)
				}
				return
			}
			if got != want {
				t.Fatalf("trip = %+v, want %+v", got, want)
			}
		})
	}
}
