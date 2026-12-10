package pushgrpc_test

import (
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/midavuha1/go-course-lab/internal/gateway/pushgrpc"
	pushv1 "github.com/midavuha1/go-course-lab/internal/generated/push/v1"
)

type fakePushServer struct {
	pushv1.UnimplementedPushServiceServer
	mu       sync.Mutex
	requests []*pushv1.SendPushRequest
	err      error
	delay    time.Duration
}

func (s *fakePushServer) SendPush(ctx context.Context, req *pushv1.SendPushRequest) (*pushv1.SendPushResponse, error) {
	s.mu.Lock()
	s.requests = append(s.requests, req)
	s.mu.Unlock()
	if s.delay > 0 {
		select {
		case <-time.After(s.delay):
		case <-ctx.Done():
			return nil, status.FromContextError(ctx.Err()).Err()
		}
	}
	if s.err != nil {
		return nil, s.err
	}
	return &pushv1.SendPushResponse{MessageId: uuid.NewString()}, nil
}

func startServer(t *testing.T) (*fakePushServer, string) {
	t.Helper()
	impl := &fakePushServer{}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	server := grpc.NewServer()
	pushv1.RegisterPushServiceServer(server, impl)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)
	return impl, listener.Addr().String()
}

func newTestClient(t *testing.T, addr string, timeout time.Duration) (*pushgrpc.Client, *sdkmetric.ManualReader) {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	metrics, err := pushgrpc.NewMetrics(provider)
	if err != nil {
		t.Fatalf("NewMetrics: %v", err)
	}
	client, err := pushgrpc.NewClient(addr, timeout, metrics)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client, reader
}

func TestClient_RequestPosition(t *testing.T) {
	server, addr := startServer(t)
	client, reader := newTestClient(t, addr, time.Second)
	tripID := uuid.New()
	driverID := uuid.New()
	for range 2 {
		if err := client.RequestPosition(context.Background(), tripID, driverID); err != nil {
			t.Fatalf("RequestPosition: %v", err)
		}
	}

	server.mu.Lock()
	requests := append([]*pushv1.SendPushRequest(nil), server.requests...)
	server.mu.Unlock()
	if len(requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(requests))
	}
	firstID, err := uuid.Parse(requests[0].GetRequestId())
	if err != nil || firstID == uuid.Nil {
		t.Fatalf("request_id = %q, want UUID", requests[0].GetRequestId())
	}
	if requests[0].GetRequestId() == requests[1].GetRequestId() {
		t.Fatal("request_id must be new for every push")
	}
	for _, req := range requests {
		if req.GetRecipientId() != driverID.String() || req.GetKind() != pushv1.PushKind_PUSH_KIND_REQUEST_POSITION || req.GetData()["trip_id"] != tripID.String() {
			t.Fatalf("unexpected request: %v", req)
		}
	}
	assertMetricCodes(t, reader, map[string]int64{"OK": 2})
}

func TestClient_RequestPosition_ErrorCodes(t *testing.T) {
	for _, code := range []codes.Code{codes.Unavailable, codes.ResourceExhausted, codes.DeadlineExceeded} {
		t.Run(code.String(), func(t *testing.T) {
			server, addr := startServer(t)
			server.err = status.Error(code, "push rejected")
			client, reader := newTestClient(t, addr, time.Second)
			err := client.RequestPosition(context.Background(), uuid.New(), uuid.New())
			if status.Code(err) != code || !strings.Contains(err.Error(), code.String()) {
				t.Fatalf("err = %v, want code %s in returned error", err, code)
			}
			assertMetricCodes(t, reader, map[string]int64{code.String(): 1})
		})
	}
}

func TestClient_RequestPosition_Timeout(t *testing.T) {
	server, addr := startServer(t)
	server.delay = 500 * time.Millisecond
	client, reader := newTestClient(t, addr, 20*time.Millisecond)
	started := time.Now()
	err := client.RequestPosition(context.Background(), uuid.New(), uuid.New())
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
	if elapsed := time.Since(started); elapsed > 300*time.Millisecond {
		t.Fatalf("timeout took %v", elapsed)
	}
	assertMetricCodes(t, reader, map[string]int64{codes.DeadlineExceeded.String(): 1})
}

func assertMetricCodes(t *testing.T, reader *sdkmetric.ManualReader, want map[string]int64) {
	t.Helper()
	var resource metricdata.ResourceMetrics
	if err := reader.Collect(context.Background(), &resource); err != nil {
		t.Fatalf("collect metrics: %v", err)
	}
	got := map[string]int64{}
	for _, scope := range resource.ScopeMetrics {
		for _, metric := range scope.Metrics {
			if metric.Name != "tripgo.push.grpc.requests" {
				continue
			}
			sum, ok := metric.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("metric type = %T, want Sum[int64]", metric.Data)
			}
			for _, point := range sum.DataPoints {
				code, ok := point.Attributes.Value(attribute.Key("code"))
				if ok {
					got[code.AsString()] = point.Value
				}
			}
		}
	}
	for code, value := range want {
		if got[code] != value {
			t.Errorf("metric code %s = %d, want %d; all metrics: %v", code, got[code], value, got)
		}
	}
}
