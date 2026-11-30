package trip_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
)

func TestNewPosition(t *testing.T) {
	now := time.Now().UTC()
	id := uuid.New()
	okPoint := trip.Point{Latitude: 59.93, Longitude: 30.33}

	tests := []struct {
		name       string
		tripID     uuid.UUID
		point      trip.Point
		recordedAt time.Time
		wantField  string
	}{
		{"valid", id, okPoint, now, ""},
		{"valid skew within a minute", id, okPoint, now.Add(30 * time.Second), ""},
		{"no trip id", uuid.Nil, okPoint, now, "trip_id"},
		{"latitude too big", id, trip.Point{Latitude: 90.1, Longitude: 30.33}, now, "coordinates.latitude"},
		{"longitude too small", id, trip.Point{Latitude: 59.93, Longitude: -180.1}, now, "coordinates.longitude"},
		{"recorded_at zero", id, okPoint, time.Time{}, "recorded_at"},
		{"recorded_at far in future", id, okPoint, now.Add(2 * time.Minute), "recorded_at"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pos, err := trip.NewPosition(tt.tripID, tt.point, tt.recordedAt, now)
			if tt.wantField == "" {
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
				if pos.TripID != tt.tripID || pos.Point != tt.point || !pos.RecordedAt.Equal(tt.recordedAt) {
					t.Fatalf("position = %+v", pos)
				}
				return
			}
			var verr *trip.ValidationError
			if !errors.As(err, &verr) {
				t.Fatalf("err = %v, want ValidationError", err)
			}
			if verr.Field != tt.wantField {
				t.Fatalf("field = %q, want %q", verr.Field, tt.wantField)
			}
		})
	}
}
