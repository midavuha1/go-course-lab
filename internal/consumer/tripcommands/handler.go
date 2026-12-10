package tripcommands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/midavuha1/go-course-lab/internal/domain/trip"
	kafkametrics "github.com/midavuha1/go-course-lab/internal/infra/kafka"
	"github.com/midavuha1/go-course-lab/internal/model"
)

type createUsecase interface {
	Create(ctx context.Context, commandID uuid.UUID, in model.CreateTripInput) (bool, error)
}

type dlq interface {
	Write(ctx context.Context, rec *kgo.Record, reason string, cause error) error
}

type Handler struct {
	uc      createUsecase
	dlq     dlq
	metrics *kafkametrics.CommandMetrics
	logger  *slog.Logger
}

func NewHandler(uc createUsecase, dlq dlq, metrics *kafkametrics.CommandMetrics, logger *slog.Logger) *Handler {
	return &Handler{uc: uc, dlq: dlq, metrics: metrics, logger: logger}
}

const reasonValidUUID = "must be a valid UUID"

type point struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type createTripCommand struct {
	CommandID  string `json:"command_id"`
	UserID     string `json:"user_id"`
	DriverID   string `json:"driver_id"`
	StartPoint point  `json:"start_point"`
	EndPoint   point  `json:"end_point"`
	Price      int64  `json:"price"`
	IssuedAt   string `json:"issued_at"`
}

func (h *Handler) Handle(ctx context.Context, rec *kgo.Record) {
	var cmd createTripCommand
	if err := json.Unmarshal(rec.Value, &cmd); err != nil {
		h.toDLQ(ctx, rec, "invalid_json", fmt.Errorf("unmarshal command: %w", err))
		return
	}

	in, commandID, err := parseCommand(cmd)
	if err != nil {
		h.toDLQ(ctx, rec, "validation", err)
		return
	}

	created, err := h.uc.Create(ctx, commandID, in)
	if err != nil {
		h.toDLQ(ctx, rec, failureReason(err), err)
		return
	}

	if !created {
		h.metrics.Consumed(ctx, "duplicate")
		h.logger.InfoContext(ctx, "duplicate command skipped",
			slog.String("command_id", commandID.String()),
			slog.String("topic", rec.Topic),
			slog.Int64("offset", rec.Offset),
		)
		return
	}

	h.metrics.Consumed(ctx, "ok")
	h.logger.InfoContext(ctx, "trip created from command",
		slog.String("command_id", commandID.String()),
		slog.String("driver_id", in.DriverID.String()),
		slog.Int64("offset", rec.Offset),
	)
}

func parseCommand(cmd createTripCommand) (model.CreateTripInput, uuid.UUID, error) {
	var in model.CreateTripInput
	commandID, err := uuid.Parse(cmd.CommandID)
	if err != nil {
		return in, uuid.Nil, &trip.ValidationError{Field: "command_id", Reason: reasonValidUUID}
	}
	userID, err := uuid.Parse(cmd.UserID)
	if err != nil {
		return in, uuid.Nil, &trip.ValidationError{Field: "user_id", Reason: reasonValidUUID}
	}
	driverID, err := uuid.Parse(cmd.DriverID)
	if err != nil {
		return in, uuid.Nil, &trip.ValidationError{Field: "driver_id", Reason: reasonValidUUID}
	}
	in = model.CreateTripInput{
		UserID:   userID,
		DriverID: driverID,
		Start:    trip.Point{Latitude: cmd.StartPoint.Latitude, Longitude: cmd.StartPoint.Longitude},
		End:      trip.Point{Latitude: cmd.EndPoint.Latitude, Longitude: cmd.EndPoint.Longitude},
		Price:    cmd.Price,
	}
	return in, commandID, nil
}

func failureReason(err error) string {
	var vErr *trip.ValidationError
	switch {
	case errors.As(err, &vErr):
		return "validation"
	case errors.Is(err, trip.ErrDriverBusy):
		return "driver_busy"
	default:
		return "internal"
	}
}

func (h *Handler) toDLQ(ctx context.Context, rec *kgo.Record, reason string, cause error) {
	h.metrics.Consumed(ctx, "dlq")
	if err := h.dlq.Write(ctx, rec, reason, cause); err != nil {
		h.logger.ErrorContext(ctx, "dlq write failed",
			slog.String("reason", reason),
			slog.String("error", err.Error()),
		)
		return
	}
	h.logger.ErrorContext(ctx, "command moved to dlq",
		slog.String("reason", reason),
		slog.String("error", cause.Error()),
		slog.String("topic", rec.Topic),
		slog.Int64("offset", rec.Offset),
	)
}
