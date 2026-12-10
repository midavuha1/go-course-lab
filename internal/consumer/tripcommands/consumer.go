package tripcommands

import (
	"context"
	"log/slog"
	"sync"

	"github.com/twmb/franz-go/pkg/kgo"

	kafkametrics "github.com/midavuha1/go-course-lab/internal/infra/kafka"
)

type Consumer struct {
	client  *kgo.Client
	handler *Handler
	metrics *kafkametrics.CommandMetrics
	logger  *slog.Logger
}

func NewConsumer(client *kgo.Client, handler *Handler, metrics *kafkametrics.CommandMetrics, logger *slog.Logger) *Consumer {
	return &Consumer{client: client, handler: handler, metrics: metrics, logger: logger}
}

func (c *Consumer) Run(ctx context.Context) {
	for {
		fetches := c.client.PollFetches(ctx)
		for _, ferr := range fetches.Errors() {
			c.logger.WarnContext(ctx, "kafka fetch error",
				slog.String("topic", ferr.Topic),
				slog.Int64("partition", int64(ferr.Partition)),
				slog.String("error", ferr.Err.Error()),
			)
		}
		c.process(ctx, fetches)
		if ctx.Err() != nil {
			c.logger.InfoContext(context.WithoutCancel(ctx), "consumer stopped")
			return
		}
	}
}

func (c *Consumer) process(ctx context.Context, fetches kgo.Fetches) {
	records := fetches.Records()
	if len(records) == 0 {
		return
	}
	ctx = context.WithoutCancel(ctx)

	highWatermarks := make(map[int32]int64)
	fetches.EachPartition(func(ftp kgo.FetchTopicPartition) {
		highWatermarks[ftp.Partition] = ftp.HighWatermark
	})

	byPartition := make(map[int32][]*kgo.Record)
	for _, rec := range records {
		byPartition[rec.Partition] = append(byPartition[rec.Partition], rec)
	}

	var wg sync.WaitGroup
	for _, recs := range byPartition {
		wg.Add(1)
		go func(recs []*kgo.Record) {
			defer wg.Done()
			for _, rec := range recs {
				c.handleOne(ctx, rec, highWatermarks[rec.Partition])
			}
		}(recs)
	}
	wg.Wait()
}

func (c *Consumer) handleOne(ctx context.Context, rec *kgo.Record, highWatermark int64) {
	c.handler.Handle(ctx, rec)
	if err := c.client.CommitRecords(ctx, rec); err != nil {
		c.logger.ErrorContext(ctx, "offset commit failed",
			slog.String("topic", rec.Topic),
			slog.Int64("partition", int64(rec.Partition)),
			slog.Int64("offset", rec.Offset),
			slog.String("error", err.Error()),
		)
	}
	c.metrics.SetLag(rec.Topic, rec.Partition, highWatermark-rec.Offset-1)
}
