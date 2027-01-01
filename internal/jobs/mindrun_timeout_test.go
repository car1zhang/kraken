package jobs

import (
	"testing"
	"time"
)

// A run is one request and lasts as long as its answer. The judge's answer
// over a week of prompts takes most of twenty minutes, so a deadline under
// that fails every daily run once a backlog exists, and each failure rewinds
// the watermark so the next window is larger still.
func TestMindRunTimeoutOutlastsALongAnswer(t *testing.T) {
	if MindRunTimeout < 30*time.Minute {
		t.Fatalf("MindRunTimeout = %v, want at least 30m: a long answer takes most of twenty minutes", MindRunTimeout)
	}
}

// The stale sweep must never catch a live run, so its age floor stays above
// the child's own deadline whatever that deadline is.
func TestMindStaleAfterOutlastsTheDeadline(t *testing.T) {
	if got := mindStaleAfter(); got <= MindRunTimeout {
		t.Fatalf("mindStaleAfter() = %v, want more than MindRunTimeout (%v)", got, MindRunTimeout)
	}
	prev := MindRunTimeout
	t.Cleanup(func() { MindRunTimeout = prev })
	MindRunTimeout = 3 * time.Hour
	if got := mindStaleAfter(); got <= 3*time.Hour {
		t.Fatalf("mindStaleAfter() = %v after the deadline moved to 3h, want more than 3h", got)
	}
}
