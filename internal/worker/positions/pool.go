package positions

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/midavuha1/go-course-lab/internal/gateway/push"
)

type Config struct {
	CheckInterval time.Duration
	StaleAfter    time.Duration
	Workers       int
	QueueSize     int
	PushTimeout   time.Duration
}

type Ticker interface {
	Channel() <-chan time.Time
	Stop()
}

type realTicker struct{ t *time.Ticker }

func (r realTicker) Channel() <-chan time.Time { return r.t.C }
func (r realTicker) Stop()                     { r.t.Stop() }

type Option func(*Pool)

func WithTickerFactory(f func(time.Duration) Ticker) Option {
	return func(p *Pool) { p.newTicker = f }
}

type queueTask struct {
	tripID   uuid.UUID
	driverID uuid.UUID
	link     trace.SpanContext
}

type Pool struct {
	repo      staleRepository
	gateway   pushGateway
	metrics   *Metrics
	logger    *slog.Logger
	tracer    trace.Tracer
	cfg       Config
	newTicker func(time.Duration) Ticker

	queue   chan queueTask
	mu      sync.Mutex
	pending map[uuid.UUID]struct{}

	ctx      context.Context
	cancel   context.CancelFunc
	scanDone chan struct{}
	wg       sync.WaitGroup
}

func New(
	repo staleRepository,
	gateway pushGateway,
	metrics *Metrics,
	logger *slog.Logger,
	tp trace.TracerProvider,
	cfg Config,
	opts ...Option,
) *Pool {
	p := &Pool{
		repo:      repo,
		gateway:   gateway,
		metrics:   metrics,
		logger:    logger,
		tracer:    tp.Tracer(meterName),
		cfg:       cfg,
		newTicker: func(d time.Duration) Ticker { return realTicker{t: time.NewTicker(d)} },
		queue:     make(chan queueTask, cfg.QueueSize),
		pending:   make(map[uuid.UUID]struct{}),
		scanDone:  make(chan struct{}),
	}
	for _, opt := range opts {
		opt(p)
	}
	return p
}

func (p *Pool) Start(ctx context.Context) {
	p.ctx, p.cancel = context.WithCancel(ctx)
	for range p.cfg.Workers {
		p.wg.Add(1)
		go p.work()
	}
	go p.scanLoop()
}

func (p *Pool) Stop(ctx context.Context) error {
	p.cancel()
	<-p.scanDone
	close(p.queue)

	done := make(chan struct{})
	go func() {
		p.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Pool) Cancel(tripID uuid.UUID) {
	p.mu.Lock()
	delete(p.pending, tripID)
	p.mu.Unlock()
}

func (p *Pool) scanLoop() {
	defer close(p.scanDone)

	t := p.newTicker(p.cfg.CheckInterval)
	defer t.Stop()

	for {
		select {
		case <-p.ctx.Done():
			return
		case <-t.Channel():
			p.scanOnce(p.ctx)
		}
	}
}

func (p *Pool) scanOnce(ctx context.Context) {
	ctx, span := p.tracer.Start(ctx, "stale trips scan")
	defer span.End()

	trips, err := p.repo.ListStale(ctx, p.cfg.StaleAfter)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "scan failed")
		p.logger.ErrorContext(ctx, "stale trips scan failed", slog.String("error", err.Error()))
		return
	}

	for _, t := range trips {
		result := p.enqueue(queueTask{tripID: t.ID, driverID: t.DriverID, link: span.SpanContext()})
		p.metrics.StaleCheck(ctx, result)
		if result == ResultDropped {
			p.logger.WarnContext(ctx, "position request queue is full, trip dropped",
				slog.String("trip_id", t.ID.String()))
		}
	}
}

func (p *Pool) enqueue(task queueTask) string {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, ok := p.pending[task.tripID]; ok {
		return ResultDuplicate
	}

	select {
	case p.queue <- task:
		p.pending[task.tripID] = struct{}{}
		p.metrics.Enqueued(p.ctx)
		return ResultQueued
	default:
		return ResultDropped
	}
}

func (p *Pool) work() {
	defer p.wg.Done()

	for task := range p.queue {
		p.metrics.Dequeued(p.ctx)

		p.mu.Lock()
		_, ok := p.pending[task.tripID]
		p.mu.Unlock()
		if !ok {
			continue
		}

		p.process(task)

		p.mu.Lock()
		delete(p.pending, task.tripID)
		p.mu.Unlock()
	}
}

func (p *Pool) process(task queueTask) {
	ctx, span := p.tracer.Start(context.WithoutCancel(p.ctx), "position request",
		trace.WithLinks(trace.Link{SpanContext: task.link}))
	defer span.End()

	p.metrics.WorkerBusy(ctx)
	defer p.metrics.WorkerFree(ctx)

	reqCtx, cancel := context.WithTimeout(ctx, p.cfg.PushTimeout)
	defer cancel()

	start := time.Now()
	err := p.gateway.RequestPosition(reqCtx, task.tripID, task.driverID)
	p.metrics.RequestDone(ctx, requestResult(err), time.Since(start))

	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "push request failed")
		p.logger.WarnContext(ctx, "position request failed",
			slog.String("trip_id", task.tripID.String()),
			slog.String("error", err.Error()),
		)
	}
}

func requestResult(err error) string {
	var statusErr *push.StatusError
	switch {
	case err == nil:
		return RequestOK
	case errors.As(err, &statusErr):
		return RequestHTTPError
	default:
		return RequestTransportError
	}
}
