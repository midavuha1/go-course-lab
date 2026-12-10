package kafka

import (
	"context"
	"fmt"
	"sync"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const meterName = "trip-service/kafka"

type EventMetrics struct {
	published metric.Int64Counter
}

func NewEventMetrics(mp metric.MeterProvider) (*EventMetrics, error) {
	meter := mp.Meter(meterName)
	published, err := meter.Int64Counter("tripgo.events.published",
		metric.WithUnit("{event}"), metric.WithDescription("Результаты публикации событий поездок"))
	if err != nil {
		return nil, fmt.Errorf("create events.published counter: %w", err)
	}
	return &EventMetrics{published: published}, nil
}

func (m *EventMetrics) Published(ctx context.Context, result string) {
	m.published.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

type partitionKey struct {
	topic     string
	partition int32
}

type CommandMetrics struct {
	consumed metric.Int64Counter

	mu   sync.RWMutex
	lags map[partitionKey]int64
}

func NewCommandMetrics(mp metric.MeterProvider) (*CommandMetrics, error) {
	meter := mp.Meter(meterName)
	consumed, err := meter.Int64Counter("tripgo.commands.consumed",
		metric.WithUnit("{command}"), metric.WithDescription("Результаты обработки команд из брокера"))
	if err != nil {
		return nil, fmt.Errorf("create commands.consumed counter: %w", err)
	}

	m := &CommandMetrics{consumed: consumed, lags: map[partitionKey]int64{}}
	_, err = meter.Int64ObservableGauge("tripgo.consumer.lag",
		metric.WithUnit("{message}"), metric.WithDescription("Лаг consumer-группы по партициям"),
		metric.WithInt64Callback(m.observeLag))
	if err != nil {
		return nil, fmt.Errorf("create consumer.lag gauge: %w", err)
	}
	return m, nil
}

func (m *CommandMetrics) Consumed(ctx context.Context, result string) {
	m.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (m *CommandMetrics) SetLag(topic string, partition int32, lag int64) {
	if lag < 0 {
		lag = 0
	}
	m.mu.Lock()
	m.lags[partitionKey{topic: topic, partition: partition}] = lag
	m.mu.Unlock()
}

func (m *CommandMetrics) observeLag(_ context.Context, observer metric.Int64Observer) error {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for key, lag := range m.lags {
		observer.Observe(lag, metric.WithAttributes(
			attribute.String("topic", key.topic),
			attribute.Int("partition", int(key.partition)),
		))
	}
	return nil
}
