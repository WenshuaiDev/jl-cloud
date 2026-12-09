// Package kafka centralizes franz-go client construction.
package kafka

import (
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

type Config struct {
	Brokers           []string
	ClientID          string
	ProducerBatchMax  int32
	ProducerLinger    time.Duration
	ConsumerGroup     string
	ConsumePartitions map[string]map[int32]kgo.Offset
}

func NewClient(cfg Config, opts ...kgo.Opt) (*kgo.Client, error) {
	if len(cfg.Brokers) == 0 {
		return nil, fmt.Errorf("at least one Kafka broker is required")
	}
	base := []kgo.Opt{
		kgo.SeedBrokers(cfg.Brokers...),
		kgo.ClientID(cfg.ClientID),
	}
	if cfg.ProducerBatchMax > 0 {
		base = append(base, kgo.ProducerBatchMaxBytes(cfg.ProducerBatchMax))
	}
	if cfg.ProducerLinger > 0 {
		base = append(base, kgo.ProducerLinger(cfg.ProducerLinger))
	}
	if cfg.ConsumerGroup != "" {
		base = append(base, kgo.ConsumerGroup(cfg.ConsumerGroup))
	}
	if len(cfg.ConsumePartitions) > 0 {
		base = append(base, kgo.ConsumePartitions(cfg.ConsumePartitions))
	}
	base = append(base, opts...)
	client, err := kgo.NewClient(base...)
	if err != nil {
		return nil, fmt.Errorf("create Kafka client: %w", err)
	}
	return client, nil
}
