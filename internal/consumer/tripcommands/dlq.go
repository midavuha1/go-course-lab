package tripcommands

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

type producer interface {
	ProduceSync(ctx context.Context, records ...*kgo.Record) kgo.ProduceResults
}

type dlqWriter struct {
	client producer
	topic  string
	now    func() time.Time
}

func NewDLQWriter(client producer, topic string) *dlqWriter {
	return &dlqWriter{client: client, topic: topic, now: time.Now}
}

func (w *dlqWriter) Write(ctx context.Context, rec *kgo.Record, reason string, cause error) error {
	out := &kgo.Record{
		Topic:   w.topic,
		Key:     rec.Key,
		Value:   rec.Value,
		Headers: append([]kgo.RecordHeader{}, rec.Headers...),
	}
	out.Headers = append(out.Headers,
		kgo.RecordHeader{Key: "dlq.reason", Value: []byte(reason)},
		kgo.RecordHeader{Key: "dlq.error", Value: []byte(cause.Error())},
		kgo.RecordHeader{Key: "dlq.original_topic", Value: []byte(rec.Topic)},
		kgo.RecordHeader{Key: "dlq.original_partition", Value: []byte(strconv.Itoa(int(rec.Partition)))},
		kgo.RecordHeader{Key: "dlq.original_offset", Value: []byte(strconv.FormatInt(rec.Offset, 10))},
		kgo.RecordHeader{Key: "dlq.occurred_at", Value: []byte(w.now().UTC().Format(time.RFC3339))},
	)
	if err := w.client.ProduceSync(ctx, out).FirstErr(); err != nil {
		return fmt.Errorf("produce to dlq: %w", err)
	}
	return nil
}
