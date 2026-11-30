package positions

import (
	"context"
	"fmt"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const meterName = "trip-service/positions-worker"

const (
	ResultQueued    = "queued"
	ResultDuplicate = "duplicate"
	ResultDropped   = "dropped"

	RequestOK             = "ok"
	RequestTransportError = "transport_error"
	RequestHTTPError      = "http_error"
)

type Metrics struct {
	staleChecks   metric.Int64Counter
	queueSize     metric.Int64UpDownCounter
	workersActive metric.Int64UpDownCounter
	requests      metric.Int64Counter
	duration      metric.Float64Histogram
}

func NewMetrics(mp metric.MeterProvider) (*Metrics, error) {
	meter := mp.Meter(meterName)

	staleChecks, err := meter.Int64Counter("tripgo.stale_checks",
		metric.WithUnit("{check}"), metric.WithDescription("Результаты постановки поездок в очередь опроса"))
	if err != nil {
		return nil, fmt.Errorf("create stale_checks counter: %w", err)
	}

	queueSize, err := meter.Int64UpDownCounter("tripgo.position_requests.queue.size",
		metric.WithUnit("{request}"), metric.WithDescription("Задач в очереди опроса прямо сейчас"))
	if err != nil {
		return nil, fmt.Errorf("create queue.size counter: %w", err)
	}

	workersActive, err := meter.Int64UpDownCounter("tripgo.position_requests.workers.active",
		metric.WithUnit("{worker}"), metric.WithDescription("Воркеров, обрабатывающих задачу прямо сейчас"))
	if err != nil {
		return nil, fmt.Errorf("create workers.active counter: %w", err)
	}

	requests, err := meter.Int64Counter("tripgo.position_requests",
		metric.WithUnit("{request}"), metric.WithDescription("Запросы в Push Service по результату"))
	if err != nil {
		return nil, fmt.Errorf("create position_requests counter: %w", err)
	}

	duration, err := meter.Float64Histogram("tripgo.position_requests.duration",
		metric.WithUnit("s"), metric.WithDescription("Длительность запроса в Push Service"))
	if err != nil {
		return nil, fmt.Errorf("create position_requests.duration histogram: %w", err)
	}

	return &Metrics{
		staleChecks:   staleChecks,
		queueSize:     queueSize,
		workersActive: workersActive,
		requests:      requests,
		duration:      duration,
	}, nil
}

func (m *Metrics) StaleCheck(ctx context.Context, result string) {
	m.staleChecks.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
}

func (m *Metrics) Enqueued(ctx context.Context) { m.queueSize.Add(ctx, 1) }

func (m *Metrics) Dequeued(ctx context.Context) { m.queueSize.Add(ctx, -1) }

func (m *Metrics) WorkerBusy(ctx context.Context) { m.workersActive.Add(ctx, 1) }

func (m *Metrics) WorkerFree(ctx context.Context) { m.workersActive.Add(ctx, -1) }

func (m *Metrics) RequestDone(ctx context.Context, result string, d time.Duration) {
	attrs := metric.WithAttributes(attribute.String("result", result))
	m.requests.Add(ctx, 1, attrs)
	m.duration.Record(ctx, d.Seconds(), attrs)
}
