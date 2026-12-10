// Package kafka centralizes franz-go client construction.
package kafka

import (
	"fmt"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
)

type Options struct {
	Brokers           []string
	ClientID          string
	ProducerBatchMax  int32
	ProducerLinger    time.Duration
	ConsumerGroup     string
	ConsumePartitions map[string]map[int32]kgo.Offset
}

func NewClient(options Options, opts ...kgo.Opt) (*kgo.Client, error) {
	if len(options.Brokers) == 0 {
		return nil, fmt.Errorf("at least one Kafka broker is required")
	}
	base := []kgo.Opt{
		kgo.SeedBrokers(options.Brokers...),
		kgo.ClientID(options.ClientID),
	}
	if options.ProducerBatchMax > 0 {
		base = append(base, kgo.ProducerBatchMaxBytes(options.ProducerBatchMax))
	}
	if options.ProducerLinger > 0 {
		base = append(base, kgo.ProducerLinger(options.ProducerLinger))
	}
	if options.ConsumerGroup != "" {
		base = append(base, kgo.ConsumerGroup(options.ConsumerGroup))
	}
	if len(options.ConsumePartitions) > 0 {
		base = append(base, kgo.ConsumePartitions(options.ConsumePartitions))
	}
	base = append(base, opts...)
	client, err := kgo.NewClient(base...)
	if err != nil {
		return nil, fmt.Errorf("create Kafka client: %w", err)
	}
	return client, nil
}
