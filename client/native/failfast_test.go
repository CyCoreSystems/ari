package native

import (
	"context"
	"testing"
	"time"
)

// TestConnectWithContextFailFastReturnsDialError covers #176: with FailFast
// set, ConnectWithContext returns the first connection error instead of
// retrying in a loop forever.
func TestConnectWithContextFailFastReturnsDialError(t *testing.T) {
	c := New(&Options{
		Username:     "user",
		Password:     "pass",
		URL:          "http://127.0.0.1:1/ari",
		WebsocketURL: "ws://127.0.0.1:1/ari/events",
		FailFast:     true,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- c.ConnectWithContext(ctx) }()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("ConnectWithContext returned nil on a refused connection")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("FailFast ConnectWithContext did not return on the first dial failure")
	}
}
