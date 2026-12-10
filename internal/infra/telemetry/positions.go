package telemetry

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel/metric"
)

type PositionMetrics struct {
	saved metric.Int64Counter
}

func NewPositionMetrics(mp metric.MeterProvider) (*PositionMetrics, error) {
	meter := mp.Meter(ServiceName)

	saved, err := meter.Int64Counter("tripgo.positions.saved",
		metric.WithUnit("{position}"), metric.WithDescription("Сохранённые координаты поездок"))
	if err != nil {
		return nil, fmt.Errorf("create positions.saved counter: %w", err)
	}

	return &PositionMetrics{saved: saved}, nil
}

func (m *PositionMetrics) PositionSaved(ctx context.Context) { m.saved.Add(ctx, 1) }
