// Package kafka предоставляет Apache Kafka реализацию EventBus.
package kafka

import (
	"time"

	"github.com/Ekstrem/DigiTFactory.Go.Libraries/seedworks/serialization"
)

// Options — настройки Kafka EventBus.
type Options struct {
	// BootstrapServers — адреса Kafka брокеров, разделённые запятыми.
	BootstrapServers string

	// TopicPrefix — префикс имён топиков (например, "domain-events" → "domain-events.mycontext").
	TopicPrefix string

	// GroupID — идентификатор consumer group.
	GroupID string

	// AutoOffsetReset — позиция чтения при отсутствии offset ("earliest" или "latest").
	AutoOffsetReset string

	// ValueObjectRegistry — explicit aliases and factories used for typed
	// ChangedValueObjects serialization. Nil supports only empty VO maps.
	ValueObjectRegistry *serialization.Registry

	// MaxAttempts — maximum number of broker attempts for writes and reads.
	// Values <= 0 use DefaultOptions.
	MaxAttempts int

	// WriteTimeout — timeout for Kafka write operations.
	WriteTimeout time.Duration

	// ReadTimeout — timeout for Kafka read operations and fetch batches.
	ReadTimeout time.Duration

	// BatchTimeout — maximum time an incomplete producer batch remains buffered.
	BatchTimeout time.Duration

	// RetryBackoff — delay before retrying an uncommitted fetch, handler, or
	// commit failure. The same message is retried before any later message.
	RetryBackoff time.Duration

	// PoisonPolicy optionally makes an explicit retry/commit decision after a
	// message cannot be deserialized or handled. Nil always retries and never
	// acknowledges the failed message.
	PoisonPolicy PoisonPolicy
}

// DefaultOptions возвращает настройки по умолчанию.
func DefaultOptions() Options {
	return Options{
		BootstrapServers: "localhost:9092",
		TopicPrefix:      "domain-events",
		GroupID:          "default-group",
		AutoOffsetReset:  "earliest",
		MaxAttempts:      3,
		WriteTimeout:     10 * time.Second,
		ReadTimeout:      10 * time.Second,
		BatchTimeout:     100 * time.Millisecond,
		RetryBackoff:     250 * time.Millisecond,
	}
}

func (o Options) withDefaults() Options {
	defaults := DefaultOptions()
	if o.BootstrapServers == "" {
		o.BootstrapServers = defaults.BootstrapServers
	}
	if o.TopicPrefix == "" {
		o.TopicPrefix = defaults.TopicPrefix
	}
	if o.GroupID == "" {
		o.GroupID = defaults.GroupID
	}
	if o.AutoOffsetReset == "" {
		o.AutoOffsetReset = defaults.AutoOffsetReset
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = defaults.MaxAttempts
	}
	if o.WriteTimeout <= 0 {
		o.WriteTimeout = defaults.WriteTimeout
	}
	if o.ReadTimeout <= 0 {
		o.ReadTimeout = defaults.ReadTimeout
	}
	if o.BatchTimeout <= 0 {
		o.BatchTimeout = defaults.BatchTimeout
	}
	if o.RetryBackoff <= 0 {
		o.RetryBackoff = defaults.RetryBackoff
	}
	return o
}
