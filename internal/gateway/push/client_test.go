package push_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/midavuha1/go-course-lab/internal/gateway/push"
)

func TestRequestPosition_Accepted(t *testing.T) {
	tripID := uuid.New()
	driverID := uuid.New()

	var got struct {
		RequestID   string            `json:"request_id"`
		RecipientID uuid.UUID         `json:"recipient_id"`
		Kind        string            `json:"kind"`
		Data        map[string]string `json:"data"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/push" || r.Method != http.MethodPost {
			t.Errorf("request = %s %s, want POST /api/v1/push", r.Method, r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()

	c := push.NewClient(srv.URL, time.Second)
	if err := c.RequestPosition(context.Background(), tripID, driverID); err != nil {
		t.Fatalf("err = %v, want nil", err)
	}

	if got.Kind != "REQUEST_POSITION" {
		t.Fatalf("kind = %q, want REQUEST_POSITION", got.Kind)
	}
	if got.RecipientID != driverID {
		t.Fatalf("recipient_id = %s, want %s", got.RecipientID, driverID)
	}
	if got.Data["trip_id"] != tripID.String() {
		t.Fatalf("data.trip_id = %q, want %s", got.Data["trip_id"], tripID)
	}
	if got.RequestID == "" {
		t.Fatal("request_id is empty")
	}
}

func TestRequestPosition_StatusCodes(t *testing.T) {
	for _, code := range []int{http.StatusBadRequest, http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(code)
			}))
			defer srv.Close()

			c := push.NewClient(srv.URL, time.Second)
			err := c.RequestPosition(context.Background(), uuid.New(), uuid.New())

			var statusErr *push.StatusError
			if !errors.As(err, &statusErr) {
				t.Fatalf("err = %v, want *push.StatusError", err)
			}
			if statusErr.StatusCode != code {
				t.Fatalf("status = %d, want %d", statusErr.StatusCode, code)
			}
		})
	}
}

func TestRequestPosition_TransportError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	srv.Close()

	c := push.NewClient(srv.URL, time.Second)
	err := c.RequestPosition(context.Background(), uuid.New(), uuid.New())
	if err == nil {
		t.Fatal("err = nil, want transport error")
	}
	var statusErr *push.StatusError
	if errors.As(err, &statusErr) {
		t.Fatalf("err = %v, want transport error, not StatusError", err)
	}
}
