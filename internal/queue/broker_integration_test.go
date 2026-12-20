//go:build integration

package queue

import (
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
	"go.uber.org/zap"
)

func startRabbit(t *testing.T) (url string, ctl func(args ...string)) {
	t.Helper()
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "rabbitmq:3.13.7-management-alpine",
			ExposedPorts: []string{"5672/tcp"},
			WaitingFor:   wait.ForLog("Server startup complete").WithStartupTimeout(2 * time.Minute),
		},
		Started: true,
	})
	if c != nil {
		t.Cleanup(func() { _ = testcontainers.TerminateContainer(c) })
	}
	require.NoError(t, err)
	host, err := c.Host(ctx)
	require.NoError(t, err)
	port, err := c.MappedPort(ctx, "5672/tcp")
	require.NoError(t, err)
	ctl = func(args ...string) {
		code, out, err := c.Exec(ctx, append([]string{"rabbitmqctl"}, args...))
		require.NoError(t, err)
		b, _ := io.ReadAll(out)
		require.Zero(t, code, string(b))
	}
	return fmt.Sprintf("amqp://guest:guest@%s:%s/", host, port.Port()), ctl
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// A21: after the broker drops the connection, publishing and consuming come
// back on their own, and readiness reports the gap.
func TestBroker_RecoversFromAConnectionLoss(t *testing.T) {
	url, rabbitmqctl := startRabbit(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	got := make(chan string, 10)
	b, err := Connect(ctx, url, zap.NewNop(), func(m amqp.Delivery) {
		got <- string(m.Body)
		_ = m.Ack(false)
	})
	require.NoError(t, err)
	require.NoError(t, b.Ready(ctx))

	receive := func(want string) {
		t.Helper()
		select {
		case body := <-got:
			require.Contains(t, body, want)
		case <-time.After(10 * time.Second):
			t.Fatalf("message %q never arrived", want)
		}
	}
	b.Publish(ctx, EventWelcomeEmail, WelcomeEmailPayload{UserID: "before"})
	receive("before")

	// What the client sees when RabbitMQ restarts: the server closes it.
	rabbitmqctl("close_all_connections", "test: simulated broker restart")
	eventually(t, "the loss is noticed", func() bool { return b.Ready(ctx) != nil })
	eventually(t, "the broker reconnects", func() bool { return b.Ready(ctx) == nil })

	b.Publish(ctx, EventWelcomeEmail, WelcomeEmailPayload{UserID: "after"})
	receive("after")

	// Twice more, to show it isn't a one-shot recovery.
	for i := range 2 {
		rabbitmqctl("close_all_connections", "again")
		eventually(t, "the loss is noticed", func() bool { return b.Ready(ctx) != nil })
		eventually(t, "the broker reconnects", func() bool { return b.Ready(ctx) == nil })
		b.Publish(ctx, EventWelcomeEmail, WelcomeEmailPayload{UserID: fmt.Sprintf("again-%d", i)})
		receive(fmt.Sprintf("again-%d", i))
	}

	cancel()
	b.Wait()
	require.ErrorIs(t, b.Ready(context.Background()), ErrBrokerDown)
}

func TestConnect_FailsFastOnABadURL(t *testing.T) {
	_, err := Connect(context.Background(), "amqp://guest:guest@127.0.0.1:1/", zap.NewNop(), func(amqp.Delivery) {})
	require.Error(t, err)
}
