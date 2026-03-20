package messaging

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"appointment-service/internal/core/ports"

	"github.com/segmentio/kafka-go"
)

type KafkaPublisher struct {
	writer *kafka.Writer
	topic  string
}

func NewKafkaPublisher(brokers []string, topic string) (*KafkaPublisher, error) {
	writer := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Topic:        topic,
		Balancer:     &kafka.LeastBytes{},
		RequiredAcks: kafka.RequireAll,
		Async:        true,
	}

	if writer == nil {
		return nil, errors.New("failed to create kafka writer")
	}

	return &KafkaPublisher{
		writer: writer,
		topic:  topic,
	}, nil
}

func (k *KafkaPublisher) Publish(ctx context.Context, event ports.AppointmentEvent) error {
	if k == nil {
		return errors.New("kafka kublisher is nil")
	}
	if k.writer == nil {
		return errors.New("kafka writer is not initialized")
	}

	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now()
	}

	value, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("failed to marshal event: %w", err)
	}

	msg := kafka.Message{
		Key:   []byte(event.Type),
		Value: value,
		Headers: []kafka.Header{
			{Key: "event_type", Value: []byte(event.Type)},
			{Key: "timestamp", Value: []byte(time.Now().Format(time.RFC3339))},
		},
	}

	if err := k.writer.WriteMessages(ctx, msg); err != nil {
		return fmt.Errorf("failed to publish event: %w", err)
	}

	return nil
}

func (k *KafkaPublisher) PublishBatch(ctx context.Context, events []ports.AppointmentEvent) error {
	if len(events) == 0 {
		return nil
	}

	messages := make([]kafka.Message, len(events))

	for i, event := range events {
		if event.Timestamp.IsZero() {
			event.Timestamp = time.Now()
		}

		value, err := json.Marshal(event)
		if err != nil {
			return fmt.Errorf("failed to marshal event %d: %w", i, err)
		}

		messages[i] = kafka.Message{
			Key:   []byte(event.Type),
			Value: value,
			Headers: []kafka.Header{
				{Key: "event_type", Value: []byte(event.Type)},
				{Key: "timestamp", Value: []byte(time.Now().Format(time.RFC3339))},
			},
		}
	}

	if err := k.writer.WriteMessages(ctx, messages...); err != nil {
		return fmt.Errorf("failed to publish batch: %w", err)
	}

	return nil
}

func (k *KafkaPublisher) Close() error {
	return k.writer.Close()
}

type KafkaConsumer struct {
	reader   *kafka.Reader
	handlers map[ports.EventType][]ports.EventHandler
}

func NewKafkaConsumer(brokers []string, topic, groupID string) *KafkaConsumer {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     brokers,
		Topic:       topic,
		GroupID:     groupID,
		MinBytes:    10e3, // 10KB
		MaxBytes:    10e6, // 10MB
		StartOffset: kafka.FirstOffset,
	})

	return &KafkaConsumer{
		reader:   reader,
		handlers: make(map[ports.EventType][]ports.EventHandler),
	}
}

func (k *KafkaConsumer) Subscribe(eventTypes []ports.EventType, handler ports.EventHandler) error {
	for _, et := range eventTypes {
		k.handlers[et] = append(k.handlers[et], handler)
	}
	return nil
}

func (k *KafkaConsumer) Start(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		msg, err := k.reader.ReadMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("failed to read message: %w", err)
		}

		var event ports.AppointmentEvent
		if err := json.Unmarshal(msg.Value, &event); err != nil {

			continue
		}

		handlers, ok := k.handlers[event.Type]
		if !ok {
			continue
		}

		for _, handler := range handlers {
			if err := handler(ctx, event); err != nil {
				continue
			}
		}
	}
}

func (k *KafkaConsumer) Close() error {
	return k.reader.Close()
}

func EnsureTopicExists(brokers []string, topic string, partitions, replicationFactor int) error {
	conn, err := kafka.Dial("tcp", brokers[0])
	if err != nil {
		return err
	}
	defer conn.Close()

	topicConfigs := []kafka.TopicConfig{
		{
			Topic:             topic,
			NumPartitions:     partitions,
			ReplicationFactor: replicationFactor,
		},
	}

	err = conn.CreateTopics(topicConfigs...)
	if err != nil {
		if err.Error() != "topic already exists" {
			return err
		}
	}

	return nil
}
