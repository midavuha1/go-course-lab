package pushgrpc

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	pushv1 "github.com/midavuha1/go-course-lab/internal/generated/push/v1"
)

type Metrics struct {
	requests metric.Int64Counter
}

func NewMetrics(mp metric.MeterProvider) (*Metrics, error) {
	meter := mp.Meter("trip-service/push-gateway")
	requests, err := meter.Int64Counter("tripgo.push.grpc.requests",
		metric.WithUnit("{request}"), metric.WithDescription("Вызовы Push Service по gRPC с кодом ответа"))
	if err != nil {
		return nil, fmt.Errorf("create push grpc requests counter: %w", err)
	}
	return &Metrics{requests: requests}, nil
}

func (m *Metrics) Record(ctx context.Context, code codes.Code) {
	m.requests.Add(ctx, 1, metric.WithAttributes(attribute.String("code", code.String())))
}

type Client struct {
	conn    *grpc.ClientConn
	stub    pushv1.PushServiceClient
	metrics *Metrics
	timeout time.Duration
	newID   func() uuid.UUID
}

func NewClient(addr string, timeout time.Duration, metrics *Metrics) (*Client, error) {
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("dial push service %s: %w", addr, err)
	}
	return &Client{
		conn:    conn,
		stub:    pushv1.NewPushServiceClient(conn),
		metrics: metrics,
		timeout: timeout,
		newID:   uuid.New,
	}, nil
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) RequestPosition(ctx context.Context, tripID, driverID uuid.UUID) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	_, err := c.stub.SendPush(ctx, &pushv1.SendPushRequest{
		RequestId:   c.newID().String(),
		RecipientId: driverID.String(),
		Kind:        pushv1.PushKind_PUSH_KIND_REQUEST_POSITION,
		Data:        map[string]string{"trip_id": tripID.String()},
	})

	code := status.Code(err)
	c.metrics.Record(ctx, code)
	if err != nil {
		return fmt.Errorf("send push REQUEST_POSITION (code %s): %w", code, err)
	}
	return nil
}
