package list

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

func toAPIList(positions []trip.Position) api.TripPositionsResponse {
	out := make([]api.TripPosition, 0, len(positions))
	for _, p := range positions {
		out = append(out, toAPI(p))
	}
	return api.TripPositionsResponse{Positions: out}
}
