package postgres

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
)

const (
	dbSystemName             = "postgresql"
	dbOperationDurationName  = "db.client.operation.duration"
	dbOperationErrorsName    = "db.client.operation.errors"
	instrumentationScopeName = "github.com/midavuha1/go-course-lab/internal/infra/postgres"
)

var collectionNamePattern = regexp.MustCompile(
	`(?i)\b(?:FROM|JOIN|INTO|UPDATE)\s+(?:[a-z_][a-z0-9_$]*\.)?"?([a-z_][a-z0-9_$]*)"?`,
)

type queryInfoContextKey struct{}

type queryInfo struct {
	startedAt      time.Time
	collectionName string
	operationName  string
}

type queryTracer struct {
	delegate          pgx.QueryTracer
	operationDuration metric.Float64Histogram
	operationErrors   metric.Int64Counter
}

func NewQueryTracer(tracerProvider trace.TracerProvider, meterProvider metric.MeterProvider) (pgx.QueryTracer, error) {
	meter := meterProvider.Meter(instrumentationScopeName)

	operationDuration, err := meter.Float64Histogram(
		dbOperationDurationName,
		metric.WithUnit("s"),
		metric.WithDescription("Duration of database client operations."),
	)
	if err != nil {
		return nil, err
	}

	operationErrors, err := meter.Int64Counter(
		dbOperationErrorsName,
		metric.WithUnit("{error}"),
		metric.WithDescription("The number of database client operation errors."),
	)
	if err != nil {
		return nil, err
	}

	return &queryTracer{
		delegate: otelpgx.NewTracer(
			otelpgx.WithTracerProvider(tracerProvider),
			otelpgx.WithMeterProvider(noop.NewMeterProvider()),
		),
		operationDuration: operationDuration,
		operationErrors:   operationErrors,
	}, nil
}

func (t *queryTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	ctx = context.WithValue(ctx, queryInfoContextKey{}, queryInfo{
		startedAt:      time.Now(),
		collectionName: collectionName(data.SQL),
		operationName:  otelpgx.SQLOperationName(ctx, data.SQL),
	})

	return t.delegate.TraceQueryStart(ctx, conn, data)
}

func (t *queryTracer) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryEndData) {
	info, ok := ctx.Value(queryInfoContextKey{}).(queryInfo)
	if !ok {
		t.delegate.TraceQueryEnd(ctx, conn, data)
		return
	}

	attrs := []attribute.KeyValue{
		attribute.String("db.system.name", dbSystemName),
		attribute.String("db.operation.name", info.operationName),
	}

	if info.collectionName != "" {
		attrs = append(attrs, attribute.String("db.collection.name", info.collectionName))
	}

	if data.Err != nil {
		attrs = append(attrs, attribute.String("error.type", errorType(data.Err)))
	}

	trace.SpanFromContext(ctx).SetAttributes(attrs...)

	elapsed := time.Since(info.startedAt).Seconds()
	t.operationDuration.Record(ctx, elapsed, metric.WithAttributes(attrs...))

	if data.Err != nil {
		t.operationErrors.Add(ctx, 1, metric.WithAttributes(attrs...))
	}

	t.delegate.TraceQueryEnd(ctx, conn, data)
}

func collectionName(sql string) string {
	matches := collectionNamePattern.FindStringSubmatch(sql)
	if len(matches) < 2 {
		return ""
	}
	return matches[1]
}

func errorType(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code != "" {
		return pgErr.Code
	}

	return reflect.TypeOf(err).String()
}
