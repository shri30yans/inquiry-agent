package jobs

import (
	"testing"
	"time"
)

func TestBackoffDoublesAndCaps(t *testing.T) {
	want := []time.Duration{time.Second, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	for attempt, expected := range want {
		if got := Backoff(attempt); got != expected {
			t.Errorf("Backoff(%d) = %s, want %s", attempt, got, expected)
		}
	}
	if got := Backoff(99); got != maxBackoff {
		t.Fatalf("Backoff(99) = %s, want cap %s", got, maxBackoff)
	}
}
