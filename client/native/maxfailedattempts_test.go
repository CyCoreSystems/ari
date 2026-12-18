package native

import (
	"context"
	"testing"
	"time"
)

// TestConnectWithContextStopsAfterMaxFailedAttempts covers #176: with
// MaxFailedAttempts set, ConnectWithContext returns the last connection error
// instead of retrying in a loop forever.
func TestConnectWithContextStopsAfterMaxFailedAttempts(t *testing.T) {
	c := New(&Options{
		Username:          "user",
		Password:          "pass",
		URL:               "http://127.0.0.1:1/ari",
		WebsocketURL:      "ws://127.0.0.1:1/ari/events",
		MaxFailedAttempts: 1,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	done := make(chan error, 1)
	go func() { done <- c.ConnectWithContext(ctx) }()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("ConnectWithContext returned nil on a refused connection")
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("ConnectWithContext did not return after the maximum number of failed attempts")
	}
}
