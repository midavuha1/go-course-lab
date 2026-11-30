package positions_test

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
	"go.uber.org/goleak"
	"go.uber.org/mock/gomock"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	"github.com/midavuha1/go-course-lab/internal/worker/positions"
)

func TestMain(m *testing.M) {
	goleak.VerifyTestMain(m)
}

type manualTicker struct {
	ch chan time.Time
}

func (m manualTicker) Channel() <-chan time.Time { return m.ch }
func (m manualTicker) Stop()                     {}

type testEnv struct {
	pool     *positions.Pool
	repo     *MockstaleRepository
	gate     *MockpushGateway
	tick     chan time.Time
	reader   *metric.ManualReader
	stopOnce *sync.Once
}

func newTestEnv(t *testing.T, cfg positions.Config) *testEnv {
	t.Helper()

	ctrl := gomock.NewController(t)
	repo := NewMockstaleRepository(ctrl)
	gate := NewMockpushGateway(ctrl)
	tick := make(chan time.Time, 1)

	reader := metric.NewManualReader()
	metrics, err := positions.NewMetrics(metric.NewMeterProvider(metric.WithReader(reader)))
	if err != nil {
		t.Fatalf("NewMetrics: %v", err)
	}

	pool := positions.New(repo, gate, metrics, slog.New(slog.DiscardHandler),
		tracenoop.NewTracerProvider(), cfg,
		positions.WithTickerFactory(func(time.Duration) positions.Ticker { return manualTicker{ch: tick} }))

	e := &testEnv{pool: pool, repo: repo, gate: gate, tick: tick, reader: reader, stopOnce: &sync.Once{}}
	t.Cleanup(func() { e.stop(t) })
	return e
}

func (e *testEnv) stop(t *testing.T) {
	t.Helper()
	e.stopOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := e.pool.Stop(ctx); err != nil {
			t.Errorf("pool stop: %v", err)
		}
	})
}

func testConfig(workers, queueSize int) positions.Config {
	return positions.Config{
		CheckInterval: time.Minute,
		StaleAfter:    time.Minute,
		Workers:       workers,
		QueueSize:     queueSize,
		PushTimeout:   time.Second,
	}
}

func staleTrip() trip.Trip {
	return trip.Trip{ID: uuid.New(), DriverID: uuid.New(), Status: trip.StatusActive}
}

func metricByResult(t *testing.T, reader *metric.ManualReader, name string) map[string]int64 {
	t.Helper()

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &rm); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	out := map[string]int64{}
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			if m.Name != name {
				continue
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("metric %s data = %T, want Sum[int64]", name, m.Data)
			}
			for _, dp := range sum.DataPoints {
				v, _ := dp.Attributes.Value("result")
				out[v.AsString()] += dp.Value
			}
		}
	}
	return out
}

func waitMetric(t *testing.T, reader *metric.ManualReader, name, result string, want int64) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for metricByResult(t, reader, name)[result] < want {
		if time.Now().After(deadline) {
			t.Fatalf("metric %s{result=%s} never reached %d", name, result, want)
		}
	}
}

func recvCall(t *testing.T, calls <-chan uuid.UUID) uuid.UUID {
	t.Helper()
	select {
	case id := <-calls:
		return id
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for push request")
		return uuid.Nil
	}
}

func TestPool_QueuesAndProcessesStaleTrips(t *testing.T) {
	e := newTestEnv(t, testConfig(1, 10))
	tripA, tripB := staleTrip(), staleTrip()
	calls := make(chan uuid.UUID, 2)

	e.repo.EXPECT().ListStale(gomock.Any(), time.Minute).Return([]trip.Trip{tripA, tripB}, nil)
	e.gate.EXPECT().RequestPosition(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, tripID, _ uuid.UUID) error {
			calls <- tripID
			return nil
		},
	).Times(2)

	e.pool.Start(context.Background())
	e.tick <- time.Now()

	got := map[uuid.UUID]bool{recvCall(t, calls): true, recvCall(t, calls): true}
	if !got[tripA.ID] || !got[tripB.ID] {
		t.Fatalf("processed = %v, want both trips", got)
	}

	checks := metricByResult(t, e.reader, "tripgo.stale_checks")
	if checks[positions.ResultQueued] != 2 {
		t.Fatalf("stale_checks = %v, want queued=2", checks)
	}
	reqs := metricByResult(t, e.reader, "tripgo.position_requests")
	if reqs[positions.RequestOK] != 2 {
		t.Fatalf("position_requests = %v, want ok=2", reqs)
	}
}

func TestPool_DuplicateNotRequeued(t *testing.T) {
	e := newTestEnv(t, testConfig(1, 10))
	tripA := staleTrip()
	called := make(chan uuid.UUID, 1)
	release := make(chan struct{})

	e.repo.EXPECT().ListStale(gomock.Any(), gomock.Any()).Return([]trip.Trip{tripA}, nil).Times(2)
	e.gate.EXPECT().RequestPosition(gomock.Any(), tripA.ID, tripA.DriverID).DoAndReturn(
		func(context.Context, uuid.UUID, uuid.UUID) error {
			called <- tripA.ID
			<-release
			return nil
		},
	).Times(1)

	e.pool.Start(context.Background())
	e.tick <- time.Now()
	recvCall(t, called)

	e.tick <- time.Now()
	waitMetric(t, e.reader, "tripgo.stale_checks", positions.ResultDuplicate, 1)
	close(release)

	checks := metricByResult(t, e.reader, "tripgo.stale_checks")
	if checks[positions.ResultQueued] != 1 || checks[positions.ResultDuplicate] != 1 {
		t.Fatalf("stale_checks = %v, want queued=1 duplicate=1", checks)
	}
}

func TestPool_CancelSkipsQueuedTrip(t *testing.T) {
	e := newTestEnv(t, testConfig(1, 2))
	tripA, tripB := staleTrip(), staleTrip()
	called := make(chan uuid.UUID, 1)
	release := make(chan struct{})

	var mu sync.Mutex
	var processed []uuid.UUID

	e.repo.EXPECT().ListStale(gomock.Any(), gomock.Any()).Return([]trip.Trip{tripA, tripB}, nil)
	e.gate.EXPECT().RequestPosition(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, tripID, _ uuid.UUID) error {
			mu.Lock()
			processed = append(processed, tripID)
			mu.Unlock()
			called <- tripID
			<-release
			return nil
		},
	).Times(1)

	e.pool.Start(context.Background())
	e.tick <- time.Now()

	if got := recvCall(t, called); got != tripA.ID {
		t.Fatalf("first processed = %s, want %s", got, tripA.ID)
	}

	e.pool.Cancel(tripB.ID)
	close(release)
	e.stop(t)

	if len(processed) != 1 || processed[0] != tripA.ID {
		t.Fatalf("processed = %v, want only %s", processed, tripA.ID)
	}
}

func TestPool_QueueFullDropsWithoutBlocking(t *testing.T) {
	e := newTestEnv(t, testConfig(1, 1))
	tripA, tripB, tripC := staleTrip(), staleTrip(), staleTrip()
	called := make(chan uuid.UUID, 2)
	release := make(chan struct{})

	e.repo.EXPECT().ListStale(gomock.Any(), gomock.Any()).Return([]trip.Trip{tripA}, nil)
	e.repo.EXPECT().ListStale(gomock.Any(), gomock.Any()).Return([]trip.Trip{tripA, tripB, tripC}, nil)
	e.gate.EXPECT().RequestPosition(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, tripID, _ uuid.UUID) error {
			called <- tripID
			<-release
			return nil
		},
	).Times(2)

	e.pool.Start(context.Background())
	e.tick <- time.Now()
	recvCall(t, called)

	e.tick <- time.Now()
	waitMetric(t, e.reader, "tripgo.stale_checks", positions.ResultDropped, 1)
	close(release)

	checks := metricByResult(t, e.reader, "tripgo.stale_checks")
	if checks[positions.ResultQueued] != 2 || checks[positions.ResultDuplicate] != 1 || checks[positions.ResultDropped] != 1 {
		t.Fatalf("stale_checks = %v, want queued=2 duplicate=1 dropped=1", checks)
	}
	if got := recvCall(t, called); got != tripB.ID {
		t.Fatalf("second processed = %s, want %s", got, tripB.ID)
	}
}

func TestPool_ProcessesManyTasksWithFixedWorkers(t *testing.T) {
	const n = 10
	e := newTestEnv(t, testConfig(4, n))

	trips := make([]trip.Trip, 0, n)
	for range n {
		trips = append(trips, staleTrip())
	}
	calls := make(chan uuid.UUID, n)

	e.repo.EXPECT().ListStale(gomock.Any(), gomock.Any()).Return(trips, nil)
	e.gate.EXPECT().RequestPosition(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, tripID, _ uuid.UUID) error {
			calls <- tripID
			return nil
		},
	).Times(n)

	e.pool.Start(context.Background())
	e.tick <- time.Now()

	got := make(map[uuid.UUID]bool, n)
	for range n {
		got[recvCall(t, calls)] = true
	}
	for _, tr := range trips {
		if !got[tr.ID] {
			t.Fatalf("trip %s not processed", tr.ID)
		}
	}
}

func TestPool_PushErrorDoesNotKillWorker(t *testing.T) {
	e := newTestEnv(t, testConfig(1, 2))
	tripA, tripB := staleTrip(), staleTrip()
	calls := make(chan uuid.UUID, 2)

	e.repo.EXPECT().ListStale(gomock.Any(), gomock.Any()).Return([]trip.Trip{tripA, tripB}, nil)
	e.gate.EXPECT().RequestPosition(gomock.Any(), tripA.ID, tripA.DriverID).DoAndReturn(
		func(_ context.Context, tripID, _ uuid.UUID) error {
			calls <- tripID
			return errors.New("push service unavailable")
		},
	)
	e.gate.EXPECT().RequestPosition(gomock.Any(), tripB.ID, tripB.DriverID).DoAndReturn(
		func(_ context.Context, tripID, _ uuid.UUID) error {
			calls <- tripID
			return nil
		},
	)

	e.pool.Start(context.Background())
	e.tick <- time.Now()

	if recvCall(t, calls) != tripA.ID || recvCall(t, calls) != tripB.ID {
		t.Fatal("worker died after push error")
	}

	reqs := metricByResult(t, e.reader, "tripgo.position_requests")
	if reqs[positions.RequestTransportError] != 1 || reqs[positions.RequestOK] != 1 {
		t.Fatalf("position_requests = %v, want transport_error=1 ok=1", reqs)
	}
}

func TestPool_TicksDoNotOverlap(t *testing.T) {
	e := newTestEnv(t, testConfig(1, 10))

	var inFlight atomic.Int32
	entered := make(chan struct{}, 2)
	release := make(chan struct{})

	e.repo.EXPECT().ListStale(gomock.Any(), gomock.Any()).DoAndReturn(
		func(context.Context, time.Duration) ([]trip.Trip, error) {
			if inFlight.Add(1) > 1 {
				t.Error("scans overlap")
			}
			defer inFlight.Add(-1)
			entered <- struct{}{}
			<-release
			return nil, nil
		},
	).Times(2)

	e.pool.Start(context.Background())
	e.tick <- time.Now()
	e.tick <- time.Now()

	<-entered
	close(release)
	<-entered
}
