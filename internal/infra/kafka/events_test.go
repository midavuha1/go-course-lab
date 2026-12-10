package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric/noop"

	domain "github.com/midavuha1/go-course-lab/internal/domain/trip"
)

type fakeProducer struct {
	records []*kgo.Record
	err     error
}

func (p *fakeProducer) ProduceSync(_ context.Context, records ...*kgo.Record) kgo.ProduceResults {
	p.records = append(p.records, records...)
	results := make(kgo.ProduceResults, 0, len(records))
	for _, record := range records {
		results = append(results, kgo.ProduceResult{Record: record, Err: p.err})
	}
	return results
}

func newTestEventMetrics(t *testing.T) *EventMetrics {
	t.Helper()
	metrics, err := NewEventMetrics(noop.NewMeterProvider())
	if err != nil {
		t.Fatalf("NewEventMetrics: %v", err)
	}
	return metrics
}

func TestEventsProducer_PublishTripCompleted(t *testing.T) {
	producer := &fakeProducer{}
	producerClient := producer
	eventID := uuid.New()
	now := time.Date(2026, 8, 24, 12, 18, 0, 0, time.UTC)
	started := now.Add(-18 * time.Minute)
	tr := domain.Trip{ID: uuid.New(), UserID: uuid.New(), DriverID: uuid.New(), Price: 1450, StartedAt: started, FinishedAt: &now}
	metrics := newTestEventMetrics(t)
	p := NewEventsProducer(producerClient, "trip.events.v1", metrics)
	p.newID = func() uuid.UUID { return eventID }
	p.now = func() time.Time { return now }

	if err := p.PublishTripCompleted(context.Background(), tr); err != nil {
		t.Fatalf("PublishTripCompleted: %v", err)
	}
	if len(producer.records) != 1 {
		t.Fatalf("records = %d, want 1", len(producer.records))
	}
	record := producer.records[0]
	if record.Topic != "trip.events.v1" || string(record.Key) != tr.ID.String() {
		t.Fatalf("unexpected topic or key: %s %s", record.Topic, record.Key)
	}
	headers := map[string]string{}
	for _, header := range record.Headers {
		headers[header.Key] = string(header.Value)
	}
	if headers["event_type"] != EventTypeTripCompleted || headers["event_id"] != eventID.String() || headers["content-type"] != "application/json" {
		t.Fatalf("unexpected headers: %v", headers)
	}
	var event tripCompletedEvent
	if err := json.Unmarshal(record.Value, &event); err != nil {
		t.Fatalf("event is not JSON: %v", err)
	}
	if event.EventID != eventID.String() || event.EventID != headers["event_id"] || event.EventType != EventTypeTripCompleted ||
		event.TripID != tr.ID.String() || event.UserID != tr.UserID.String() || event.DriverID != tr.DriverID.String() ||
		event.Price != 1450 || event.StartedAt != started.Format(time.RFC3339) ||
		event.FinishedAt != now.Format(time.RFC3339) || event.OccurredAt != now.Format(time.RFC3339) {
		t.Fatalf("unexpected event: %+v", event)
	}
}

func TestEventsProducer_PublishError(t *testing.T) {
	wantErr := errors.New("broker unavailable")
	producer := &fakeProducer{err: wantErr}
	p := NewEventsProducer(producer, "trip.events.v1", newTestEventMetrics(t))
	err := p.PublishTripCompleted(context.Background(), domain.Trip{ID: uuid.New()})
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}
