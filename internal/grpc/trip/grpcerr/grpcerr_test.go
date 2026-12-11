package grpcerr_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	domain "github.com/midavuha1/go-course-lab/internal/domain/trip"
	"github.com/midavuha1/go-course-lab/internal/grpc/trip/grpcerr"
)

func TestError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		code codes.Code
	}{
		{name: "validation", err: &domain.ValidationError{Field: "price", Reason: "must be positive"}, code: codes.InvalidArgument},
		{name: "wrapped validation", err: fmt.Errorf("create: %w", &domain.ValidationError{Field: "price", Reason: "bad"}), code: codes.InvalidArgument},
		{name: "not found", err: domain.ErrTripNotFound, code: codes.NotFound},
		{name: "completed", err: domain.ErrTripCompleted, code: codes.FailedPrecondition},
		{name: "driver busy", err: domain.ErrDriverBusy, code: codes.AlreadyExists},
		{name: "canceled", err: context.Canceled, code: codes.Canceled},
		{name: "deadline", err: context.DeadlineExceeded, code: codes.DeadlineExceeded},
		{name: "internal", err: errors.New("password=secret"), code: codes.Internal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := grpcerr.Error(tt.err)
			if status.Code(err) != tt.code {
				t.Fatalf("code = %s, want %s; err = %v", status.Code(err), tt.code, err)
			}
			if tt.code == codes.Internal && status.Convert(err).Message() != "internal error" {
				t.Fatalf("internal details leaked: %v", err)
			}
		})
	}
	if err := grpcerr.Error(nil); err != nil {
		t.Fatalf("nil error = %v", err)
	}
}
