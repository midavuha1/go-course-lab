//go:build integration

package tripcommands_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"go.opentelemetry.io/otel/metric/noop"

	"github.com/midavuha1/go-course-lab/internal/config"
	"github.com/midavuha1/go-course-lab/internal/consumer/tripcommands"
	kafkametrics "github.com/midavuha1/go-course-lab/internal/infra/kafka"
	"github.com/midavuha1/go-course-lab/internal/infra/postgres"
	"github.com/midavuha1/go-course-lab/internal/infra/postgres/transaction"
	triprepo "github.com/midavuha1/go-course-lab/internal/repository/trip"
	"github.com/midavuha1/go-course-lab/internal/usecase/trip/createcommand"
)

const integrationContentType = "content-type"

func TestConsumerIntegration_CommandsAndDLQ(t *testing.T) {
	brokers := os.Getenv("BROKER_BROKERS")
	databaseURL := os.Getenv("DATABASE_URL")
	if brokers == "" || databaseURL == "" {
		t.Fatal("BROKER_BROKERS and DATABASE_URL are required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	pool := newIntegrationPool(t, databaseURL)
	admin, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	if err != nil {
		t.Fatalf("create admin client: %v", err)
	}
	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")
	commandsTopic := "trip.commands.it." + suffix
	dlqTopic := "trip.commands.dlq.it." + suffix
	createIntegrationTopics(t, ctx, admin, commandsTopic, dlqTopic)

	producer, err := kgo.NewClient(kgo.SeedBrokers(brokers))
	if err != nil {
		t.Fatalf("create producer: %v", err)
	}
	consumerClient, err := kgo.NewClient(
		kgo.SeedBrokers(brokers),
		kgo.ConsumerGroup("trip-service-it-"+suffix),
		kgo.ConsumeTopics(commandsTopic),
		kgo.DisableAutoCommit(),
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()),
	)
	if err != nil {
		t.Fatalf("create consumer: %v", err)
	}

	metrics, err := kafkametrics.NewCommandMetrics(noop.NewMeterProvider())
	if err != nil {
		t.Fatalf("create metrics: %v", err)
	}
	tx := transaction.New(pool)
	repo := triprepo.New(tx, 3*time.Second)
	handler := tripcommands.NewHandler(
		createcommand.New(repo, tx),
		tripcommands.NewDLQWriter(producer, dlqTopic),
		metrics,
		slog.New(slog.DiscardHandler),
	)
	consumer := tripcommands.NewConsumer(consumerClient, handler, metrics, slog.New(slog.DiscardHandler))
	consumerCtx, stopConsumer := context.WithCancel(context.Background())
	consumerDone := make(chan struct{})
	go func() {
		defer close(consumerDone)
		consumer.Run(consumerCtx)
	}()

	t.Cleanup(func() {
		stopConsumer()
		select {
		case <-consumerDone:
		case <-time.After(10 * time.Second):
			t.Error("consumer did not stop")
		}
		consumerClient.Close()
		deleteIntegrationTopics(admin, commandsTopic, dlqTopic)
		admin.Close()
		producer.Close()
		pool.Close()
	})

	first := newIntegrationCommand(t)
	produceIntegrationRecord(t, ctx, producer, &kgo.Record{
		Topic: commandsTopic, Key: []byte(first.driverID.String()), Value: first.body,
		Headers: []kgo.RecordHeader{{Key: integrationContentType, Value: []byte("application/json")}},
	})
	waitIntegrationTripCount(t, ctx, pool, first.userID, 1)

	produceIntegrationRecord(t, ctx, producer, &kgo.Record{
		Topic: commandsTopic, Key: []byte(first.driverID.String()), Value: first.body,
		Headers: []kgo.RecordHeader{{Key: integrationContentType, Value: []byte("application/json")}},
	})
	broken := []byte("{")
	produceIntegrationRecord(t, ctx, producer, &kgo.Record{
		Topic: commandsTopic, Key: []byte(first.driverID.String()), Value: broken,
		Headers: []kgo.RecordHeader{{Key: integrationContentType, Value: []byte("application/json")}},
	})
	second := newIntegrationCommand(t)
	produceIntegrationRecord(t, ctx, producer, &kgo.Record{
		Topic: commandsTopic, Key: []byte(second.driverID.String()), Value: second.body,
		Headers: []kgo.RecordHeader{{Key: integrationContentType, Value: []byte("application/json")}},
	})
	waitIntegrationTripCount(t, ctx, pool, second.userID, 1)
	waitIntegrationTripCount(t, ctx, pool, first.userID, 1)

	dlqClient, err := kgo.NewClient(
		kgo.SeedBrokers(brokers),
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
			dlqTopic: {0: kgo.NewOffset().AtStart()},
		}),
	)
	if err != nil {
		t.Fatalf("create DLQ reader: %v", err)
	}
	defer dlqClient.Close()
	record := pollIntegrationDLQ(t, ctx, dlqClient, broken)
	headers := map[string]string{}
	for _, header := range record.Headers {
		headers[header.Key] = string(header.Value)
	}
	for _, key := range []string{"dlq.reason", "dlq.error", "dlq.original_topic", "dlq.original_partition", "dlq.original_offset", "dlq.occurred_at"} {
		if headers[key] == "" {
			t.Errorf("DLQ header %s is empty; headers: %v", key, headers)
		}
	}
	if headers["dlq.reason"] != "invalid_json" || headers["dlq.original_topic"] != commandsTopic {
		t.Errorf("unexpected DLQ headers: %v", headers)
	}

	for _, userID := range []uuid.UUID{first.userID, second.userID} {
		if _, err := pool.Exec(context.Background(), "DELETE FROM trips WHERE user_id = $1", userID); err != nil {
			t.Errorf("delete test trips: %v", err)
		}
	}
}

type integrationCommand struct {
	body      []byte
	commandID uuid.UUID
	userID    uuid.UUID
	driverID  uuid.UUID
}

func newIntegrationCommand(t *testing.T) integrationCommand {
	t.Helper()
	command := integrationCommand{commandID: uuid.New(), userID: uuid.New(), driverID: uuid.New()}
	body, err := json.Marshal(map[string]any{
		"command_id": command.commandID.String(), "user_id": command.userID.String(), "driver_id": command.driverID.String(),
		"start_point": map[string]float64{"latitude": 59.9398, "longitude": 30.3146},
		"end_point":   map[string]float64{"latitude": 59.929, "longitude": 30.3626},
		"price":       1450, "issued_at": time.Now().UTC().Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("marshal command: %v", err)
	}
	command.body = body
	return command
}

func newIntegrationPool(t *testing.T, databaseURL string) *pgxpool.Pool {
	t.Helper()
	pool, err := postgres.NewPool(context.Background(), config.Config{
		DatabaseURL: databaseURL, DatabaseMaxConns: 4, DatabaseMaxConnLifetime: time.Minute, DatabaseConnectTimeout: 5 * time.Second,
	}, nil)
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	return pool
}

func createIntegrationTopics(t *testing.T, ctx context.Context, client *kgo.Client, topics ...string) {
	t.Helper()
	req := kmsg.NewCreateTopicsRequest()
	req.TimeoutMillis = 10000
	for _, topic := range topics {
		req.Topics = append(req.Topics, kmsg.CreateTopicsRequestTopic{Topic: topic, NumPartitions: 1, ReplicationFactor: 1})
	}
	resp, err := req.RequestWith(ctx, client)
	if err != nil {
		t.Fatalf("create topics: %v", err)
	}
	for _, topic := range resp.Topics {
		if topic.ErrorCode != 0 {
			message := ""
			if topic.ErrorMessage != nil {
				message = *topic.ErrorMessage
			}
			t.Fatalf("create topic %s: code %d: %s", topic.Topic, topic.ErrorCode, message)
		}
	}
}

func deleteIntegrationTopics(client *kgo.Client, topics ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req := kmsg.NewDeleteTopicsRequest()
	req.TopicNames = topics
	req.TimeoutMillis = 10000
	_, _ = req.RequestWith(ctx, client)
}

func produceIntegrationRecord(t *testing.T, ctx context.Context, client *kgo.Client, record *kgo.Record) {
	t.Helper()
	if err := client.ProduceSync(ctx, record).FirstErr(); err != nil {
		t.Fatalf("produce to %s: %v", record.Topic, err)
	}
}

func waitIntegrationTripCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID, want int) {
	t.Helper()
	waitCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	var lastErr error
	for {
		var count int
		lastErr = pool.QueryRow(waitCtx, "SELECT count(*) FROM trips WHERE user_id = $1", userID).Scan(&count)
		if lastErr == nil && count == want {
			return
		}
		select {
		case <-waitCtx.Done():
			t.Fatalf("trip count for user %s did not become %d: last count %d, err %v: %v", userID, want, count, lastErr, waitCtx.Err())
		case <-ticker.C:
		}
	}
}

func pollIntegrationDLQ(t *testing.T, ctx context.Context, client *kgo.Client, wantValue []byte) *kgo.Record {
	t.Helper()
	pollCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for {
		fetches := client.PollRecords(pollCtx, 100)
		if err := fetches.Err0(); err != nil && !errorsIsContext(err) {
			t.Fatalf("poll DLQ: %v", err)
		}
		var found *kgo.Record
		fetches.EachRecord(func(record *kgo.Record) {
			if bytes.Equal(record.Value, wantValue) {
				copy := *record
				found = &copy
			}
		})
		if found != nil {
			return found
		}
		if pollCtx.Err() != nil {
			t.Fatalf("DLQ message not found: %v", pollCtx.Err())
		}
	}
}

func errorsIsContext(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
