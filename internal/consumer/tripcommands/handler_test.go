package tripcommands

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel/metric/noop"

	domain "github.com/midavuha1/go-course-lab/internal/domain/trip"
	kafkametrics "github.com/midavuha1/go-course-lab/internal/infra/kafka"
	"github.com/midavuha1/go-course-lab/internal/model"
)

const (
	testCommandsTopic    = "trip.commands.v1"
	testReasonValidation = "validation"
)

type fakeCreateUsecase struct {
	created bool
	err     error
	calls   int
	input   model.CreateTripInput
	command uuid.UUID
}

func (u *fakeCreateUsecase) Create(_ context.Context, commandID uuid.UUID, in model.CreateTripInput) (bool, error) {
	u.calls++
	u.command = commandID
	u.input = in
	return u.created, u.err
}

type dlqCall struct {
	record *kgo.Record
	reason string
	cause  error
}

type fakeDLQ struct {
	calls []dlqCall
	err   error
}

func (d *fakeDLQ) Write(_ context.Context, rec *kgo.Record, reason string, cause error) error {
	d.calls = append(d.calls, dlqCall{record: rec, reason: reason, cause: cause})
	return d.err
}

func newTestCommandMetrics(t *testing.T) *kafkametrics.CommandMetrics {
	t.Helper()
	metrics, err := kafkametrics.NewCommandMetrics(noop.NewMeterProvider())
	if err != nil {
		t.Fatalf("NewCommandMetrics: %v", err)
	}
	return metrics
}

func validCommand(t *testing.T) ([]byte, uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	commandID := uuid.New()
	userID := uuid.New()
	driverID := uuid.New()
	body, err := json.Marshal(map[string]any{
		"command_id": commandID.String(), "user_id": userID.String(), "driver_id": driverID.String(),
		"start_point": map[string]float64{"latitude": 59.9398, "longitude": 30.3146},
		"end_point":   map[string]float64{"latitude": 59.929, "longitude": 30.3626},
		"price":       1450, "issued_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("marshal command: %v", err)
	}
	return body, commandID, userID, driverID
}

func newTestHandler(t *testing.T, uc createUsecase, dlq dlq) *Handler {
	t.Helper()
	return NewHandler(uc, dlq, newTestCommandMetrics(t), slog.New(slog.DiscardHandler))
}

func TestHandler_ValidCommand(t *testing.T) {
	uc := &fakeCreateUsecase{created: true}
	dlq := &fakeDLQ{}
	body, commandID, userID, driverID := validCommand(t)
	rec := &kgo.Record{Topic: testCommandsTopic, Key: []byte(driverID.String()), Value: body}
	newTestHandler(t, uc, dlq).Handle(context.Background(), rec)

	if uc.calls != 1 || uc.command != commandID || uc.input.UserID != userID || uc.input.DriverID != driverID || uc.input.Price != 1450 {
		t.Fatalf("unexpected usecase call: %+v, command %s", uc, uc.command)
	}
	if len(dlq.calls) != 0 {
		t.Fatalf("valid command went to DLQ: %+v", dlq.calls)
	}
}

func TestHandler_DuplicateCommand(t *testing.T) {
	uc := &fakeCreateUsecase{created: false}
	dlq := &fakeDLQ{}
	body, _, _, driverID := validCommand(t)
	rec := &kgo.Record{Topic: testCommandsTopic, Key: []byte(driverID.String()), Value: body}
	h := newTestHandler(t, uc, dlq)
	h.Handle(context.Background(), rec)
	h.Handle(context.Background(), rec)

	if uc.calls != 2 {
		t.Fatalf("usecase calls = %d, want 2", uc.calls)
	}
	if len(dlq.calls) != 0 {
		t.Fatalf("duplicate went to DLQ: %+v", dlq.calls)
	}
}

func TestHandler_BrokenMessageDoesNotBlockNext(t *testing.T) {
	uc := &fakeCreateUsecase{created: true}
	dlq := &fakeDLQ{}
	h := newTestHandler(t, uc, dlq)
	broken := &kgo.Record{Topic: testCommandsTopic, Partition: 3, Offset: 10, Value: []byte(`{"command_id":`)}
	h.Handle(context.Background(), broken)

	body, commandID, _, driverID := validCommand(t)
	next := &kgo.Record{Topic: testCommandsTopic, Partition: 3, Offset: 11, Key: []byte(driverID.String()), Value: body}
	h.Handle(context.Background(), next)

	if len(dlq.calls) != 1 || dlq.calls[0].reason != "invalid_json" || dlq.calls[0].record != broken {
		t.Fatalf("unexpected DLQ calls: %+v", dlq.calls)
	}
	if uc.calls != 1 || uc.command != commandID {
		t.Fatalf("next command was not processed: calls %d, command %s", uc.calls, uc.command)
	}
}

func TestHandler_UsecaseErrorsGoToDLQ(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		reason string
	}{
		{name: "driver busy", err: domain.ErrDriverBusy, reason: "driver_busy"},
		{name: "validation", err: &domain.ValidationError{Field: "price", Reason: "bad"}, reason: testReasonValidation},
		{name: "internal", err: errors.New("database unavailable"), reason: "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := &fakeCreateUsecase{err: tt.err}
			dlq := &fakeDLQ{}
			body, _, _, _ := validCommand(t)
			newTestHandler(t, uc, dlq).Handle(context.Background(), &kgo.Record{Value: body})
			if len(dlq.calls) != 1 || dlq.calls[0].reason != tt.reason || !errors.Is(dlq.calls[0].cause, tt.err) {
				t.Fatalf("unexpected DLQ calls: %+v", dlq.calls)
			}
		})
	}
}

func TestHandler_InvalidFieldsGoToDLQ(t *testing.T) {
	uc := &fakeCreateUsecase{created: true}
	dlq := &fakeDLQ{}
	newTestHandler(t, uc, dlq).Handle(context.Background(), &kgo.Record{Value: []byte(`{"command_id":"bad"}`)})
	if uc.calls != 0 || len(dlq.calls) != 1 || dlq.calls[0].reason != testReasonValidation {
		t.Fatalf("usecase calls %d, DLQ calls %+v", uc.calls, dlq.calls)
	}
}
