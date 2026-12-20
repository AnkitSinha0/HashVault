package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.uber.org/zap"
)

const (
	exchangeName = "hashvault.events"
	queueName    = "hashvault.email"
)

// ErrBrokerDown is what Ready returns while the broker connection is lost.
var ErrBrokerDown = errors.New("rabbitmq connection lost, reconnecting")

// Broker owns the RabbitMQ connection, publishes events, and feeds the email
// queue to a handler. It used to be a bare *amqp.Connection: after a broker
// restart the publisher and the consumer stayed dead until the API restarted,
// while /health said ok (A21). Now a supervisor notices the connection close,
// redials with backoff, and redeclares the topology and the consumer.
type Broker struct {
	url    string
	log    *zap.Logger
	handle func(amqp.Delivery)

	minBackoff, maxBackoff time.Duration

	mu    sync.Mutex
	conn  *amqp.Connection
	pubCh *amqp.Channel
	ready atomic.Bool
	done  chan struct{}
}

// Connect dials once and fails if the broker is unreachable, so a wrong URL
// still stops the boot. After that it keeps the connection alive until ctx
// is cancelled. handle receives every message from the email queue and must
// Ack or Nack it.
func Connect(ctx context.Context, url string, log *zap.Logger, handle func(amqp.Delivery)) (*Broker, error) {
	b := &Broker{
		url: url, log: log, handle: handle,
		minBackoff: 100 * time.Millisecond, maxBackoff: 30 * time.Second,
		done: make(chan struct{}),
	}
	if err := b.connect(ctx); err != nil {
		return nil, err
	}
	go b.supervise(ctx)
	return b, nil
}

// connect dials and sets up everything that dies with a connection: the
// publish channel, the exchange, the queue and its binding, and the consumer.
func (b *Broker) connect(ctx context.Context) error {
	conn, err := amqp.Dial(b.url)
	if err != nil {
		return fmt.Errorf("rabbitmq dial: %w", err)
	}
	pubCh, err := setup(ctx, conn, b.handle, b.log)
	if err != nil {
		_ = conn.Close()
		return err
	}
	b.mu.Lock()
	b.conn, b.pubCh = conn, pubCh
	b.mu.Unlock()
	b.ready.Store(true)
	b.log.Info("rabbitmq connected")
	return nil
}

func setup(ctx context.Context, conn *amqp.Connection, handle func(amqp.Delivery), log *zap.Logger) (*amqp.Channel, error) {
	pubCh, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("opening publish channel: %w", err)
	}
	// Topic exchange: routes by routing key pattern (email.*, file.*, etc.)
	// Durable: survives a broker restart. Declaring is idempotent, so doing it
	// on every reconnect is safe.
	if err := pubCh.ExchangeDeclare(exchangeName, "topic", true, false, false, false, nil); err != nil {
		return nil, fmt.Errorf("declaring exchange: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("opening consume channel: %w", err)
	}
	q, err := ch.QueueDeclare(queueName, true, false, false, false, nil)
	if err != nil {
		return nil, fmt.Errorf("declaring queue: %w", err)
	}
	for _, key := range []string{EventWelcomeEmail, EventOTPEmail} {
		if err := ch.QueueBind(q.Name, key, exchangeName, false, nil); err != nil {
			return nil, fmt.Errorf("binding %s: %w", key, err)
		}
	}
	// Prefetch 1: process and ack one message before fetching the next.
	if err := ch.Qos(1, 0, false); err != nil {
		return nil, fmt.Errorf("setting prefetch: %w", err)
	}
	msgs, err := ch.Consume(q.Name, "", false, false, false, false, nil)
	if err != nil {
		return nil, fmt.Errorf("consuming: %w", err)
	}
	// The deliveries channel closes with the connection, which ends this
	// goroutine; the next connect starts a new one.
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-msgs:
				if !ok {
					return
				}
				handle(msg)
			}
		}
	}()
	log.Info("queue consumer started", zap.String("queue", queueName))
	return pubCh, nil
}

func (b *Broker) supervise(ctx context.Context) {
	defer close(b.done)
	for {
		b.mu.Lock()
		closed := b.conn.NotifyClose(make(chan *amqp.Error, 1))
		b.mu.Unlock()

		select {
		case <-ctx.Done():
			b.ready.Store(false)
			b.mu.Lock()
			_ = b.conn.Close()
			b.mu.Unlock()
			return
		case err := <-closed:
			b.ready.Store(false)
			b.log.Warn("rabbitmq connection lost", zap.Any("reason", err))
		}

		for wait := b.minBackoff; ; wait = min(wait*2, b.maxBackoff) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			err := b.connect(ctx)
			if err == nil {
				break
			}
			b.log.Warn("rabbitmq reconnect failed", zap.Error(err), zap.Duration("next_try_in", min(wait*2, b.maxBackoff)))
		}
	}
}

// Publish sends an event, fire-and-forget: a registration must not fail
// because the welcome email can't be queued. While the broker is down the
// event is logged and dropped; a durable outbox would be needed to keep it.
func (b *Broker) Publish(ctx context.Context, routingKey string, payload any) {
	body, err := json.Marshal(payload)
	if err != nil {
		b.log.Error("queue: marshal failed", zap.String("event", routingKey), zap.Error(err))
		return
	}
	if !b.ready.Load() {
		b.log.Error("queue: broker down, event dropped", zap.String("event", routingKey))
		return
	}
	// One publisher at a time per channel, so frames from two goroutines can't
	// interleave on the wire.
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.pubCh.PublishWithContext(ctx, exchangeName, routingKey, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent, // message survives broker restart
		Body:         body,
	}); err != nil {
		b.log.Error("queue: publish failed", zap.String("event", routingKey), zap.Error(err))
	}
}

// Ready reports whether the broker connection is up, for the readiness check.
func (b *Broker) Ready(context.Context) error {
	if !b.ready.Load() {
		return ErrBrokerDown
	}
	return nil
}

// Wait blocks until the supervisor has stopped after ctx was cancelled.
func (b *Broker) Wait() { <-b.done }
