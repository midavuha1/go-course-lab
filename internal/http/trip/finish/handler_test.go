package finish_test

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
	"github.com/midavuha1/go-course-lab/internal/http/trip/finish"
)

func TestHandle(t *testing.T) {
	id := uuid.New()
	errDB := errors.New("connection reset by peer")
	finishedAt := time.Now()

	tests := []struct {
		name       string
		ucTrip     trip.Trip
		ucErr      error
		wantStatus int
		wantCode   string
		leak       string
	}{
		{
			"active trip finishes",
			trip.Trip{ID: id, Status: trip.StatusCompleted, StartedAt: time.Now(), FinishedAt: &finishedAt},
			nil, http.StatusOK, "", "",
		},
		{"already completed", trip.Trip{}, trip.ErrTripCompleted, http.StatusConflict, "trip_completed", ""},
		{"not found", trip.Trip{}, trip.ErrTripNotFound, http.StatusNotFound, "trip_not_found", ""},
		{"internal error without details", trip.Trip{}, errDB, http.StatusInternalServerError, "internal_error", errDB.Error()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := NewMockusecase(gomock.NewController(t))
			uc.EXPECT().Finish(gomock.Any(), id).Return(tt.ucTrip, tt.ucErr)

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/trips/"+id.String()+"/finish", nil)
			finish.New(uc, slog.New(slog.DiscardHandler)).Handle(rec, req, id)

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
			var got api.Trip
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Id != id || got.Status != api.Completed {
				t.Fatalf("trip = %+v (%v), want completed trip id %s", got, err, id)
			}
		})
	}
}
