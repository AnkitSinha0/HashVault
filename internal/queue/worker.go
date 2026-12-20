package queue

import (
	"encoding/json"

	amqp "github.com/rabbitmq/amqp091-go"
	"go.uber.org/zap"
)

// Worker handles messages from the email queue. The Broker delivers them and
// restarts delivery after a reconnect.
type Worker struct {
	log *zap.Logger
}

func NewWorker(log *zap.Logger) *Worker {
	return &Worker{log: log}
}

// Handle processes one message and acks it, or nacks a malformed one
// without requeueing it (a DLQ arrives in Phase 6).
func (w *Worker) Handle(msg amqp.Delivery) {
	switch msg.RoutingKey {
	case EventWelcomeEmail:
		var p WelcomeEmailPayload
		if err := json.Unmarshal(msg.Body, &p); err != nil {
			w.log.Error("worker: bad welcome payload", zap.Error(err))
			_ = msg.Nack(false, false) // don't requeue malformed messages
			return
		}
		// TODO Phase 6: replace with real SMTP call
		w.log.Info("worker: sending welcome email", zap.String("user_id", p.UserID))

	case EventOTPEmail:
		var p OTPEmailPayload
		if err := json.Unmarshal(msg.Body, &p); err != nil {
			w.log.Error("worker: bad OTP payload", zap.Error(err))
			_ = msg.Nack(false, false)
			return
		}
		// TODO Phase 6: replace with real SMTP call. Never log the OTP.
		w.log.Info("worker: sending OTP email")

	default:
		w.log.Warn("worker: unknown routing key", zap.String("key", msg.RoutingKey))
	}
	_ = msg.Ack(false)
}
