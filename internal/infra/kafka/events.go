package kafka

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
)

const EventTypeTripCompleted = "trip.completed"

type tripCompletedEvent struct {
	EventID    string `json:"event_id"`
	EventType  string `json:"event_type"`
	TripID     string `json:"trip_id"`
	UserID     string `json:"user_id"`
	DriverID   string `json:"driver_id"`
	Price      int64  `json:"price"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	OccurredAt string `json:"occurred_at"`
}

type producer interface {
	ProduceSync(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults
}

type EventsProducer struct {
	client  producer
	topic   string
	metrics *EventMetrics
	newID   func() uuid.UUID
	now     func() time.Time
}

func NewEventsProducer(client producer, topic string, metrics *EventMetrics) *EventsProducer {
	return &EventsProducer{
		client:  client,
		topic:   topic,
		metrics: metrics,
		newID:   uuid.New,
		now:     time.Now,
	}
}

func (p *EventsProducer) PublishTripCompleted(ctx context.Context, t trip.Trip) error {
	eventID := p.newID()
	payload := tripCompletedEvent{
		EventID:    eventID.String(),
		EventType:  EventTypeTripCompleted,
		TripID:     t.ID.String(),
		UserID:     t.UserID.String(),
		DriverID:   t.DriverID.String(),
		Price:      t.Price,
		StartedAt:  t.StartedAt.UTC().Format(time.RFC3339),
		OccurredAt: p.now().UTC().Format(time.RFC3339),
	}
	if t.FinishedAt != nil {
		payload.FinishedAt = t.FinishedAt.UTC().Format(time.RFC3339)
	}

	body, err := json.Marshal(payload)
	if err != nil {
		p.metrics.Published(ctx, "error")
		return fmt.Errorf("marshal trip completed event: %w", err)
	}

	rec := &kgo.Record{
		Topic: p.topic,
		Key:   []byte(t.ID.String()),
		Value: body,
		Headers: []kgo.RecordHeader{
			{Key: "event_type", Value: []byte(EventTypeTripCompleted)},
			{Key: "event_id", Value: []byte(eventID.String())},
			{Key: "content-type", Value: []byte("application/json")},
		},
	}

	if err := p.client.ProduceSync(ctx, rec).FirstErr(); err != nil {
		p.metrics.Published(ctx, "error")
		return fmt.Errorf("produce trip completed event: %w", err)
	}
	p.metrics.Published(ctx, "ok")
	return nil
}
