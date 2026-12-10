package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	HTTPAddr        string
	LogLevel        string
	ShutdownTimeout time.Duration

	DatabaseURL             string
	DatabaseMaxConns        int32
	DatabaseMinConns        int32
	DatabaseMaxConnLifetime time.Duration
	DatabaseConnectTimeout  time.Duration
	DatabaseQueryTimeout    time.Duration

	PositionCheckInterval time.Duration
	PositionStaleAfter    time.Duration
	PositionWorkers       int
	PositionQueueSize     int

	PushHTTPURL        string
	PushRequestTimeout time.Duration

	GRPCAddr      string
	PushGRPCAddr  string
	PushTransport string

	BrokerBrokers        string
	TripEventsTopic      string
	TripCommandsTopic    string
	TripCommandsDLQTopic string
	ConsumerGroup        string
}

func mustString(key string) (string, error) {
	v := os.Getenv(key)
	if v == "" {
		return "", fmt.Errorf("required env %s is not set", key)
	}
	return v, nil
}

func mustDuration(key string) (time.Duration, error) {
	s, err := mustString(key)
	if err != nil {
		return 0, err
	}

	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("env %s: %w", key, err)
	}

	return d, nil
}

func mustInt32(key string) (int32, error) {
	s, err := mustString(key)
	if err != nil {
		return 0, err
	}

	v, err := strconv.ParseInt(s, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("env %s: %w", key, err)
	}

	return int32(v), nil
}

func (c Config) validate() error {
	if c.ShutdownTimeout <= 0 {
		return fmt.Errorf("SHUTDOWN_TIMEOUT must be positive, got %v", c.ShutdownTimeout)
	}
	if c.DatabaseMaxConnLifetime <= 0 {
		return fmt.Errorf("DATABASE_MAX_CONN_LIFETIME must be positive, got %v", c.DatabaseMaxConnLifetime)
	}
	if c.DatabaseConnectTimeout <= 0 {
		return fmt.Errorf("DATABASE_CONNECT_TIMEOUT must be positive, got %v", c.DatabaseConnectTimeout)
	}
	if c.DatabaseQueryTimeout <= 0 {
		return fmt.Errorf("DATABASE_QUERY_TIMEOUT must be positive, got %v", c.DatabaseQueryTimeout)
	}
	if c.DatabaseMaxConns <= 0 {
		return fmt.Errorf("DATABASE_MAX_CONNS must be positive, got %d", c.DatabaseMaxConns)
	}
	if c.DatabaseMinConns < 0 {
		return fmt.Errorf("DATABASE_MIN_CONNS must be non-negative, got %d", c.DatabaseMinConns)
	}
	if c.DatabaseMinConns > c.DatabaseMaxConns {
		return fmt.Errorf("DATABASE_MIN_CONNS (%d) cannot be greater than DATABASE_MAX_CONNS (%d)", c.DatabaseMinConns, c.DatabaseMaxConns)
	}
	if c.PositionCheckInterval <= 0 {
		return fmt.Errorf("POSITION_CHECK_INTERVAL must be positive, got %v", c.PositionCheckInterval)
	}
	if c.PositionStaleAfter <= 0 {
		return fmt.Errorf("POSITION_STALE_AFTER must be positive, got %v", c.PositionStaleAfter)
	}
	if c.PositionWorkers <= 0 {
		return fmt.Errorf("POSITION_WORKERS must be positive, got %d", c.PositionWorkers)
	}
	if c.PositionQueueSize <= 0 {
		return fmt.Errorf("POSITION_QUEUE_SIZE must be positive, got %d", c.PositionQueueSize)
	}
	if c.PushRequestTimeout <= 0 {
		return fmt.Errorf("PUSH_REQUEST_TIMEOUT must be positive, got %v", c.PushRequestTimeout)
	}
	if c.PushTransport != "grpc" && c.PushTransport != "http" {
		return fmt.Errorf("PUSH_TRANSPORT must be grpc or http, got %q", c.PushTransport)
	}
	return nil
}

func Load() (Config, error) {
	var cfg Config
	var err error

	cfg.HTTPAddr, err = mustString("HTTP_ADDR")
	if err != nil {
		return Config{}, err
	}

	cfg.ShutdownTimeout, err = mustDuration("SHUTDOWN_TIMEOUT")
	if err != nil {
		return Config{}, err
	}

	cfg.DatabaseURL, err = mustString("DATABASE_URL")
	if err != nil {
		return Config{}, err
	}

	cfg.DatabaseMaxConns, err = mustInt32("DATABASE_MAX_CONNS")
	if err != nil {
		return Config{}, err
	}

	cfg.DatabaseMinConns, err = mustInt32("DATABASE_MIN_CONNS")
	if err != nil {
		return Config{}, err
	}

	cfg.DatabaseMaxConnLifetime, err = mustDuration("DATABASE_MAX_CONN_LIFETIME")
	if err != nil {
		return Config{}, err
	}

	cfg.DatabaseConnectTimeout, err = mustDuration("DATABASE_CONNECT_TIMEOUT")
	if err != nil {
		return Config{}, err
	}

	cfg.DatabaseQueryTimeout, err = mustDuration("DATABASE_QUERY_TIMEOUT")
	if err != nil {
		return Config{}, err
	}

	cfg.LogLevel = os.Getenv("LOG_LEVEL")
	if cfg.LogLevel == "" {
		cfg.LogLevel = "info"
	}

	cfg.PositionCheckInterval = durationOrDefault("POSITION_CHECK_INTERVAL", 30*time.Second)
	cfg.PositionStaleAfter = durationOrDefault("POSITION_STALE_AFTER", 60*time.Second)
	cfg.PositionWorkers = intOrDefault("POSITION_WORKERS", 4)
	cfg.PositionQueueSize = intOrDefault("POSITION_QUEUE_SIZE", 100)

	cfg.PushHTTPURL, err = mustString("PUSH_HTTP_URL")
	if err != nil {
		return Config{}, err
	}

	cfg.PushRequestTimeout = durationOrDefault("PUSH_REQUEST_TIMEOUT", time.Second)

	cfg.GRPCAddr, err = mustString("GRPC_ADDR")
	if err != nil {
		return Config{}, err
	}

	cfg.PushGRPCAddr, err = mustString("PUSH_GRPC_ADDR")
	if err != nil {
		return Config{}, err
	}

	cfg.PushTransport = stringOrDefault("PUSH_TRANSPORT", "grpc")

	cfg.BrokerBrokers, err = mustString("BROKER_BROKERS")
	if err != nil {
		return Config{}, err
	}

	cfg.TripEventsTopic = stringOrDefault("TRIP_EVENTS_TOPIC", "trip.events.v1")
	cfg.TripCommandsTopic = stringOrDefault("TRIP_COMMANDS_TOPIC", "trip.commands.v1")
	cfg.TripCommandsDLQTopic = stringOrDefault("TRIP_COMMANDS_DLQ_TOPIC", "trip.commands.v1.dlq")
	cfg.ConsumerGroup = stringOrDefault("CONSUMER_GROUP", "trip-service")

	if err := cfg.validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func stringOrDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func durationOrDefault(key string, def time.Duration) time.Duration {
	s := os.Getenv(key)
	if s == "" {
		return def
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return def
	}
	return d
}

func intOrDefault(key string, def int) int {
	s := os.Getenv(key)
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return def
	}
	return v
}
