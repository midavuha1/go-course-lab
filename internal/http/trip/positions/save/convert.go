package save

import (
	"github.com/midavuha1/go-course-lab/api"
	"github.com/midavuha1/go-course-lab/internal/domain/trip"
)

func toAPI(p trip.Position) api.TripPosition {
	return api.TripPosition{
		Id:     p.ID,
		TripId: p.TripID,
		Coordinates: api.Coordinates{
			Latitude:  p.Point.Latitude,
			Longitude: p.Point.Longitude,
		},
		RecordedAt: p.RecordedAt,
	}
}
