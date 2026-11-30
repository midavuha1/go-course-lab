package list_test

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	"github.com/midavuha1/go-course-lab/api"
	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	"github.com/midavuha1/go-course-lab/internal/http/trip/positions/list"
)

func TestHandle(t *testing.T) {
	id := uuid.New()
	errDB := errors.New("connection reset by peer")
	recordedAt := time.Now().UTC()

	tests := []struct {
		name       string
		setup      func(uc *Mockusecase)
		wantStatus int
		wantCode   string
		leak       string
	}{
		{
			"route returned",
			func(uc *Mockusecase) {
				uc.EXPECT().List(gomock.Any(), id).Return([]trip.Position{
					{ID: 2, TripID: id, Point: trip.Point{Latitude: 59.93, Longitude: 30.33}, RecordedAt: recordedAt},
					{ID: 1, TripID: id, Point: trip.Point{Latitude: 59.94, Longitude: 30.34}, RecordedAt: recordedAt.Add(-time.Minute)},
				}, nil)
			},
			http.StatusOK, "", "",
		},
		{
			"trip not found",
			func(uc *Mockusecase) {
				uc.EXPECT().List(gomock.Any(), id).Return(nil, trip.ErrTripNotFound)
			},
			http.StatusNotFound, "trip_not_found", "",
		},
		{
			"internal error without details",
			func(uc *Mockusecase) {
				uc.EXPECT().List(gomock.Any(), id).Return(nil, errDB)
			},
			http.StatusInternalServerError, "internal_error", errDB.Error(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := NewMockusecase(gomock.NewController(t))
			tt.setup(uc)

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/trips/"+id.String()+"/positions", nil)
			list.New(uc, slog.New(slog.DiscardHandler)).Handle(rec, req, id)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if tt.leak != "" && strings.Contains(rec.Body.String(), tt.leak) {
				t.Fatalf("internal error leaked to client: %s", rec.Body)
			}
			if tt.wantCode != "" {
				var p api.Problem
				if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil || p.Code != tt.wantCode {
					t.Fatalf("problem = %+v (%v), want code %q", p, err, tt.wantCode)
				}
				return
			}
			var got api.TripPositionsResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Positions) != 2 {
				t.Fatalf("response = %+v (%v), want 2 positions", got, err)
			}
			if got.Positions[0].Id != 2 || got.Positions[1].Id != 1 {
				t.Fatalf("order = %+v, want usecase order preserved", got.Positions)
			}
		})
	}
}
