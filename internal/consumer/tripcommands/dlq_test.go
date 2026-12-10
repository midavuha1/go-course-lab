package tripcommands

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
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

func TestDLQWriter_Write(t *testing.T) {
	producer := &fakeProducer{}
	writer := NewDLQWriter(producer, "trip.commands.v1.dlq")
	occurredAt := time.Date(2026, 8, 24, 12, 18, 0, 0, time.UTC)
	writer.now = func() time.Time { return occurredAt }
	original := &kgo.Record{
		Topic: testCommandsTopic, Partition: 3, Offset: 42,
		Key: []byte("driver-id"), Value: []byte(`{"broken":true}`),
		Headers: []kgo.RecordHeader{{Key: "content-type", Value: []byte("application/json")}},
	}
	cause := errors.New("invalid command")
	if err := writer.Write(context.Background(), original, testReasonValidation, cause); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if len(producer.records) != 1 {
		t.Fatalf("records = %d, want 1", len(producer.records))
	}
	got := producer.records[0]
	if got.Topic != "trip.commands.v1.dlq" || !bytes.Equal(got.Key, original.Key) || !bytes.Equal(got.Value, original.Value) {
		t.Fatalf("original message changed: %+v", got)
	}
	headers := map[string]string{}
	for _, header := range got.Headers {
		headers[header.Key] = string(header.Value)
	}
	want := map[string]string{
		"content-type": "application/json", "dlq.reason": testReasonValidation, "dlq.error": "invalid command",
		"dlq.original_topic": testCommandsTopic, "dlq.original_partition": "3", "dlq.original_offset": "42",
		"dlq.occurred_at": "2026-08-24T12:18:00Z",
	}
	for key, value := range want {
		if headers[key] != value {
			t.Errorf("header %s = %q, want %q", key, headers[key], value)
		}
	}
	if len(got.Headers) != len(original.Headers)+6 {
		t.Fatalf("headers = %d, want %d", len(got.Headers), len(original.Headers)+6)
	}
}

func TestDLQWriter_WriteError(t *testing.T) {
	wantErr := errors.New("broker unavailable")
	writer := NewDLQWriter(&fakeProducer{err: wantErr}, "trip.commands.v1.dlq")
	err := writer.Write(context.Background(), &kgo.Record{}, "internal", errors.New("cause"))
	if !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
}
