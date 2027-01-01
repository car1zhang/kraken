package main

import (
	"testing"
	"time"

	"kraken/internal/jobs"
)

// `kraken mm replay` must outlast the server's own deadline, or the client
// gives up first and the server's answer (a timeout note included) is lost.
// The wait follows the deadline when the deadline moves.
func TestMMReplayTimeoutOutlastsTheRun(t *testing.T) {
	if got := mmReplayTimeout(); got <= jobs.MindRunTimeout {
		t.Fatalf("mmReplayTimeout() = %v, want more than jobs.MindRunTimeout (%v)", got, jobs.MindRunTimeout)
	}
	prev := jobs.MindRunTimeout
	t.Cleanup(func() { jobs.MindRunTimeout = prev })
	jobs.MindRunTimeout = 2 * time.Hour
	if got := mmReplayTimeout(); got <= 2*time.Hour {
		t.Fatalf("mmReplayTimeout() = %v after the deadline moved to 2h, want more than 2h", got)
	}
}
