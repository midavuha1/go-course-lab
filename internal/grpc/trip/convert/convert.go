package convert

import (
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	domain "github.com/midavuha1/go-course-lab/internal/domain/trip"
	tripv1 "github.com/midavuha1/go-course-lab/internal/generated/trip/v1"
	"github.com/midavuha1/go-course-lab/internal/model"
)

const (
	reasonRequired  = "is required"
	reasonValidUUID = "must be a valid UUID"
)

func CreateInput(req *tripv1.CreateTripRequest) (model.CreateTripInput, error) {
	var in model.CreateTripInput
	if req == nil {
		return in, &domain.ValidationError{Field: "request", Reason: reasonRequired}
	}
	userID, err := uuid.Parse(req.GetUserId())
	if err != nil {
		return in, &domain.ValidationError{Field: "user_id", Reason: reasonValidUUID}
	}
	driverID, err := uuid.Parse(req.GetDriverId())
	if err != nil {
		return in, &domain.ValidationError{Field: "driver_id", Reason: reasonValidUUID}
	}
	if req.GetStartPoint() == nil {
		return in, &domain.ValidationError{Field: "start_point", Reason: reasonRequired}
	}
	if req.GetEndPoint() == nil {
		return in, &domain.ValidationError{Field: "end_point", Reason: reasonRequired}
	}
	return model.CreateTripInput{
		UserID:   userID,
		DriverID: driverID,
		Start:    PointFromProto(req.GetStartPoint()),
		End:      PointFromProto(req.GetEndPoint()),
		Price:    req.GetPrice(),
	}, nil
}

func TripID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, &domain.ValidationError{Field: "trip_id", Reason: reasonValidUUID}
	}
	return id, nil
}

func PointFromProto(p *tripv1.Coordinates) domain.Point {
	if p == nil {
		return domain.Point{}
	}
	return domain.Point{Latitude: p.GetLatitude(), Longitude: p.GetLongitude()}
}

func PointToProto(p domain.Point) *tripv1.Coordinates {
	return &tripv1.Coordinates{Latitude: p.Latitude, Longitude: p.Longitude}
}

func TimeToProto(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func StatusToProto(s domain.Status) tripv1.TripStatus {
	switch s {
	case domain.StatusActive:
		return tripv1.TripStatus_TRIP_STATUS_ACTIVE
	case domain.StatusCompleted:
		return tripv1.TripStatus_TRIP_STATUS_COMPLETED
	default:
		return tripv1.TripStatus_TRIP_STATUS_UNSPECIFIED
	}
}

func StatusFromProto(s tripv1.TripStatus) domain.Status {
	switch s {
	case tripv1.TripStatus_TRIP_STATUS_ACTIVE:
		return domain.StatusActive
	case tripv1.TripStatus_TRIP_STATUS_COMPLETED:
		return domain.StatusCompleted
	default:
		return domain.Status("")
	}
}

func TripToProto(t domain.Trip) *tripv1.Trip {
	out := &tripv1.Trip{
		Id:         t.ID.String(),
		UserId:     t.UserID.String(),
		DriverId:   t.DriverID.String(),
		StartPoint: PointToProto(t.Start),
		EndPoint:   PointToProto(t.End),
		Price:      t.Price,
		Status:     StatusToProto(t.Status),
		StartedAt:  TimeToProto(t.StartedAt),
	}
	if t.FinishedAt != nil {
		out.FinishedAt = TimeToProto(*t.FinishedAt)
	}
	if t.LastPositionAt != nil {
		out.LastPositionAt = TimeToProto(*t.LastPositionAt)
	}
	return out
}

func PositionToProto(p domain.Position) *tripv1.Position {
	return &tripv1.Position{
		Id:          p.ID,
		TripId:      p.TripID.String(),
		Coordinates: PointToProto(p.Point),
		RecordedAt:  TimeToProto(p.RecordedAt),
	}
}

func PositionsToProto(positions []domain.Position) *tripv1.ListPositionsResponse {
	out := &tripv1.ListPositionsResponse{Positions: make([]*tripv1.Position, 0, len(positions))}
	for _, p := range positions {
		out.Positions = append(out.Positions, PositionToProto(p))
	}
	return out
}
