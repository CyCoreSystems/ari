package native

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CyCoreSystems/ari/v6"
)

// TestRecordingIDsArePathEscaped covers #159: a recording ID is a name, and a
// name can contain a slash (a path-shaped recording name used to produce a
// request to a different endpoint). The ID must reach the URL escaped.
func TestRecordingIDsArePathEscaped(t *testing.T) {
	var got []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.EscapedPath())
		w.Write([]byte("{}"))
	}))
	defer server.Close()

	c := New(&Options{
		Application: "test",
		URL:         server.URL,
		Username:    "user",
		Password:    "pass",
	})
	key := ari.NewKey(ari.LiveRecordingKey, "some/else/name")

	if _, err := c.LiveRecording().Data(key); err != nil {
		t.Fatalf("live recording Data: %v", err)
	}
	if err := c.LiveRecording().Stop(key); err != nil {
		t.Fatalf("live recording Stop: %v", err)
	}
	if err := c.StoredRecording().Delete(key); err != nil {
		t.Fatalf("stored recording Delete: %v", err)
	}

	want := []string{
		"/recordings/live/some%2Felse%2Fname",
		"/recordings/live/some%2Felse%2Fname/stop",
		"/recordings/stored/some%2Felse%2Fname",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d requests %v, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("request %d: got %q, want %q", i, got[i], want[i])
		}
	}
}
