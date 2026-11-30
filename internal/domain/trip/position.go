package trip

import (
	"time"

	"github.com/google/uuid"
)

const maxRecordedAtSkew = time.Minute

type Position struct {
	ID         int64
	TripID     uuid.UUID
	Point      Point
	RecordedAt time.Time
}

func NewPosition(tripID uuid.UUID, p Point, recordedAt, now time.Time) (Position, error) {
	pos := Position{
		TripID:     tripID,
		Point:      p,
		RecordedAt: recordedAt,
	}
	if err := pos.validate(now); err != nil {
		return Position{}, err
	}
	return pos, nil
}

func (p Position) validate(now time.Time) error {
	if p.TripID == uuid.Nil {
		return &ValidationError{Field: "trip_id", Reason: reasonRequired}
	}
	if err := validatePoint("coordinates", p.Point); err != nil {
		return err
	}
	if p.RecordedAt.IsZero() {
		return &ValidationError{Field: "recorded_at", Reason: reasonRequired}
	}
	if p.RecordedAt.After(now.Add(maxRecordedAtSkew)) {
		return &ValidationError{Field: "recorded_at", Reason: "must not be in the future"}
	}
	return nil
}
