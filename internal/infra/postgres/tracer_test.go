package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/midavuha1/go-course-lab/internal/infra/postgres"
)

type testEnv struct {
	tracer pgx.QueryTracer
	tp     *sdktrace.TracerProvider
	spans  *tracetest.SpanRecorder
	reader *sdkmetric.ManualReader
}

func newTestEnv(t *testing.T) testEnv {
	t.Helper()

	spans := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))

	tracer, err := postgres.NewQueryTracer(tp, mp)
	if err != nil {
		t.Fatalf("NewQueryTracer: %v", err)
	}
	return testEnv{tracer: tracer, tp: tp, spans: spans, reader: reader}
}

func (e testEnv) queryCtx(sql string) context.Context {
	ctx, parent := e.tp.Tracer("test").Start(context.Background(), "request")
	_ = parent
	return e.tracer.TraceQueryStart(ctx, nil, pgx.TraceQueryStartData{SQL: sql})
}

func spanAttrs(t *testing.T, spans *tracetest.SpanRecorder) map[string]string {
	t.Helper()

	ended := spans.Ended()
	if len(ended) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(ended))
	}
	attrs := make(map[string]string, len(ended[0].Attributes()))
	for _, a := range ended[0].Attributes() {
		attrs[string(a.Key)] = a.Value.AsString()
	}
	return attrs
}

func histogramAttrs(t *testing.T, reader *sdkmetric.ManualReader, name string) []attribute.Set {
	t.Helper()

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			hist, ok := m.Data.(metricdata.Histogram[float64])
			if !ok {
				t.Fatalf("metric %s data = %T, want Histogram[float64]", name, m.Data)
			}
			sets := make([]attribute.Set, 0, len(hist.DataPoints))
			for _, dp := range hist.DataPoints {
				sets = append(sets, dp.Attributes)
			}
			return sets
		}
	}
	t.Fatalf("metric %s not collected", name)
	return nil
}

func counterValue(t *testing.T, reader *sdkmetric.ManualReader, name string) int64 {
	t.Helper()

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("metric %s data = %T, want Sum[int64]", name, m.Data)
			}
			var total int64
			for _, dp := range sum.DataPoints {
				total += dp.Value
			}
			return total
		}
	}
	return 0
}

func TestQueryTracer_SuccessAttributes(t *testing.T) {
	e := newTestEnv(t)

	ctx := e.queryCtx("SELECT id, status FROM trips WHERE id = $1")
	e.tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{})

	attrs := spanAttrs(t, e.spans)
	if attrs["db.system.name"] != "postgresql" {
		t.Fatalf("db.system.name = %q, want postgresql", attrs["db.system.name"])
	}
	if attrs["db.operation.name"] != "SELECT" {
		t.Fatalf("db.operation.name = %q, want SELECT", attrs["db.operation.name"])
	}
	if attrs["db.collection.name"] != "trips" {
		t.Fatalf("db.collection.name = %q, want trips", attrs["db.collection.name"])
	}
	if v, ok := attrs["error.type"]; ok {
		t.Fatalf("error.type = %q on successful query, want absent", v)
	}

	sets := histogramAttrs(t, e.reader, "db.client.operation.duration")
	if len(sets) != 1 {
		t.Fatalf("duration data points = %d, want 1", len(sets))
	}
	if v, ok := sets[0].Value("db.collection.name"); !ok || v.AsString() != "trips" {
		t.Fatalf("duration db.collection.name = %q (%v), want trips", v.AsString(), ok)
	}
	if _, ok := sets[0].Value("error.type"); ok {
		t.Fatal("duration has error.type on successful query, want absent")
	}
}

func TestQueryTracer_ErrorAttributes(t *testing.T) {
	e := newTestEnv(t)

	pgErr := &pgconn.PgError{Code: "23514", ConstraintName: "trip_status_history_to_status_check"}
	ctx := e.queryCtx("INSERT INTO trip_status_history (trip_id, from_status, to_status, reason) VALUES ($1, $2, $3, $4)")
	e.tracer.TraceQueryEnd(ctx, nil, pgx.TraceQueryEndData{Err: pgErr})

	attrs := spanAttrs(t, e.spans)
	if attrs["db.collection.name"] != "trip_status_history" {
		t.Fatalf("db.collection.name = %q, want trip_status_history", attrs["db.collection.name"])
	}
	if attrs["error.type"] != "23514" {
		t.Fatalf("error.type = %q, want 23514", attrs["error.type"])
	}

	sets := histogramAttrs(t, e.reader, "db.client.operation.duration")
	if len(sets) != 1 {
		t.Fatalf("duration data points = %d, want 1", len(sets))
	}
	if v, ok := sets[0].Value("error.type"); !ok || v.AsString() != "23514" {
		t.Fatalf("duration error.type = %q (%v), want 23514", v.AsString(), ok)
	}

	if got := counterValue(t, e.reader, "db.client.operation.errors"); got != 1 {
		t.Fatalf("errors counter = %d, want 1", got)
	}
}
