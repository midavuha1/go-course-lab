package save_test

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
	"github.com/midavuha1/go-course-lab/internal/http/trip/positions/save"
)

const codeInvalidRequest = "invalid_request"

func TestHandle(t *testing.T) {
	id := uuid.New()
	errDB := errors.New("connection reset by peer")
	recordedAt := time.Now().UTC()
	body := `{"coordinates":{"latitude":59.935,"longitude":30.335},"recorded_at":"` + recordedAt.Format(time.RFC3339Nano) + `"}`

	tests := []struct {
		name       string
		body       string
		setup      func(uc *Mockusecase)
		wantStatus int
		wantCode   string
		leak       string
	}{
		{
			"position saved",
			body,
			func(uc *Mockusecase) {
				uc.EXPECT().Save(gomock.Any(), id, trip.Point{Latitude: 59.935, Longitude: 30.335}, gomock.Any()).
					Return(trip.Position{ID: 42, TripID: id, Point: trip.Point{Latitude: 59.935, Longitude: 30.335}, RecordedAt: recordedAt}, nil)
			},
			http.StatusCreated, "", "",
		},
		{"invalid body", `{`, nil, http.StatusBadRequest, codeInvalidRequest, ""},
		{
			"missing coordinates",
			`{"recorded_at":"` + recordedAt.Format(time.RFC3339Nano) + `"}`,
			nil,
			http.StatusBadRequest, codeInvalidRequest, "",
		},
		{
			"coordinates out of range",
			body,
			func(uc *Mockusecase) {
				uc.EXPECT().Save(gomock.Any(), id, gomock.Any(), gomock.Any()).
					Return(trip.Position{}, &trip.ValidationError{Field: "coordinates.latitude", Reason: "must be between -90 and 90"})
			},
			http.StatusBadRequest, codeInvalidRequest, "",
		},
		{
			"trip not found",
			body,
			func(uc *Mockusecase) {
				uc.EXPECT().Save(gomock.Any(), id, gomock.Any(), gomock.Any()).Return(trip.Position{}, trip.ErrTripNotFound)
			},
			http.StatusNotFound, "trip_not_found", "",
		},
		{
			"trip completed",
			body,
			func(uc *Mockusecase) {
				uc.EXPECT().Save(gomock.Any(), id, gomock.Any(), gomock.Any()).Return(trip.Position{}, trip.ErrTripCompleted)
			},
			http.StatusConflict, "trip_completed", "",
		},
		{
			"internal error without details",
			body,
			func(uc *Mockusecase) {
				uc.EXPECT().Save(gomock.Any(), id, gomock.Any(), gomock.Any()).Return(trip.Position{}, errDB)
			},
			http.StatusInternalServerError, "internal_error", errDB.Error(),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := NewMockusecase(gomock.NewController(t))
			if tt.setup != nil {
				tt.setup(uc)
			}

			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/trips/"+id.String()+"/positions", strings.NewReader(tt.body))
			save.New(uc, slog.New(slog.DiscardHandler)).Handle(rec, req, id)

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
			var got api.TripPosition
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.Id != 42 || got.TripId != id {
				t.Fatalf("position = %+v (%v), want id 42 trip %s", got, err, id)
			}
		})
	}
}
