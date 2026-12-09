package jobs

// resourcectx_edge_test.go — athena-edge's blind suite for slice "signals"
// of 50-contract.md (simplify-harness): resourceBlock, ResourceContext and
// the Recall delivery. Written from the contract text alone; the working
// tree's resourcectx.go and recall.go were never opened. Dimension: EDGES
// (the five-minute staleness edge, the advice thresholds, omitted parts, nil
// inputs, failed reads, non-lead sessions). Happy paths are athena-logic's.

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kraken/internal/core"
	"kraken/internal/store"
)

const (
	edgeResHeader    = "[kraken resources] "
	edgeAdviceFull   = "Context is nearly full: finish the current step and hand off."
	edgeAdviceOut    = "The account is nearly out: finish fast and start no new fan-out."
	edgeAdviceRoomy  = "There is headroom: use it."
	edgeResSeparator = " · "
)

var edgeResNow = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

// edgeResT is T: HandoffThreshold() as a whole percent.
func edgeResT() int { return int(math.Round(HandoffThreshold())) }

func edgeResCtxPart(n int) string {
	return fmt.Sprintf("context %d%% used (auto-handoff at %d%%)", n, edgeResT())
}

// edgeResLines splits a block into its two lines, tolerating one trailing
// newline (the contract does not say whether the block ends with one).
func edgeResLines(t *testing.T, got string) (string, string) {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(got, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("block has %d lines, want 2:\n%q", len(lines), got)
	}
	return lines[0], lines[1]
}

func edgeResFill(pct float64, at time.Time) CellContext {
	return CellContext{SessionID: "sess", Pct: pct, Window: 200000, Used: int64(pct * 2000), At: at.UnixMilli()}
}

func edgeResWin(p float64) *core.UsageWindow { return &core.UsageWindow{Percent: p} }

// Contract: "Returns \"\" when no part below applies."
func TestBlindEdgeResourceBlockNothingApplies(t *testing.T) {
	cases := map[string]string{
		"all zero":            resourceBlock(CellContext{}, false, nil, time.Time{}, edgeResNow),
		"fill but !haveFill":  resourceBlock(edgeResFill(50, edgeResNow), false, nil, time.Time{}, edgeResNow),
		"fill at zero":        resourceBlock(CellContext{SessionID: "s", Pct: 50}, true, nil, time.Time{}, edgeResNow),
		"acct without window": resourceBlock(CellContext{}, false, &core.AccountUsage{Slug: "a"}, time.Time{}, edgeResNow),
		"acct non-fable model": resourceBlock(CellContext{}, false, &core.AccountUsage{
			Slug: "a", Models: []core.ModelWindow{{Name: "Opus", Percent: 50}, {Name: "Sonnet", Percent: 99}},
		}, time.Time{}, edgeResNow),
		"stale acct without window": resourceBlock(CellContext{}, false, &core.AccountUsage{Slug: "a", Stale: true}, time.Time{}, edgeResNow),
	}
	for name, got := range cases {
		if got != "" {
			t.Errorf("%s: got %q, want \"\"", name, got)
		}
	}
}

// Contract: context part "omitted when ... `fill.At` is more than five
// minutes before `now`": exactly five minutes is kept, one milli more is not.
func TestBlindEdgeResourceBlockFiveMinuteEdge(t *testing.T) {
	got := resourceBlock(edgeResFill(50, edgeResNow.Add(-5*time.Minute)), true, nil, time.Time{}, edgeResNow)
	if got == "" {
		t.Fatal("fill exactly five minutes old: got \"\", want the context part")
	}
	l1, l2 := edgeResLines(t, got)
	if want := edgeResHeader + edgeResCtxPart(50); l1 != want {
		t.Errorf("line one = %q, want %q", l1, want)
	}
	if l2 != edgeAdviceRoomy {
		t.Errorf("line two = %q, want %q", l2, edgeAdviceRoomy)
	}

	stale := edgeResNow.Add(-5*time.Minute - time.Millisecond)
	if got := resourceBlock(edgeResFill(50, stale), true, nil, time.Time{}, edgeResNow); got != "" {
		t.Errorf("fill 5m0.001s old (only part): got %q, want \"\"", got)
	}
	// A stale fill beside a job part: the job part alone, no context.
	got = resourceBlock(edgeResFill(99, stale), true, nil, edgeResNow.Add(-10*time.Minute), edgeResNow)
	l1, l2 = edgeResLines(t, got)
	if want := edgeResHeader + "job running 10m"; l1 != want {
		t.Errorf("stale fill + job: line one = %q, want %q", l1, want)
	}
	if l2 != edgeAdviceRoomy {
		t.Errorf("stale fill + job: advice %q, want %q (a stale 99%% must not drive advice)", l2, edgeAdviceRoomy)
	}
}

// Contract: N is the fill rounded to a whole percent; the advice is
// "Context is nearly full..." when "N is within ten points of T or above it".
func TestBlindEdgeResourceBlockContextAdviceThreshold(t *testing.T) {
	T := edgeResT()
	cases := []struct {
		pct    float64
		wantN  int
		advice string
	}{
		{float64(T - 10), T - 10, edgeAdviceFull},
		{float64(T-11) + 0.6, T - 10, edgeAdviceFull}, // rounds up into the band
		{float64(T-11) + 0.4, T - 11, edgeAdviceRoomy},
		{float64(T - 11), T - 11, edgeAdviceRoomy},
		{float64(T), T, edgeAdviceFull},
		{float64(T + 1), T + 1, edgeAdviceFull},
		{100, 100, edgeAdviceFull},
		{0, 0, edgeAdviceRoomy},
	}
	for _, c := range cases {
		got := resourceBlock(edgeResFill(c.pct, edgeResNow), true, nil, time.Time{}, edgeResNow)
		l1, l2 := edgeResLines(t, got)
		if want := edgeResHeader + edgeResCtxPart(c.wantN); l1 != want {
			t.Errorf("pct %.1f: line one %q, want %q", c.pct, l1, want)
		}
		if l2 != c.advice {
			t.Errorf("pct %.1f (T=%d): advice %q, want %q", c.pct, T, l2, c.advice)
		}
	}
}

// Contract: the account advice fires "when any printed account window is 90
// or more": 90 does, 89 does not, for each of the three windows.
func TestBlindEdgeResourceBlockAccountAdviceThreshold(t *testing.T) {
	mk := func(s, w, f float64) *core.AccountUsage {
		return &core.AccountUsage{Slug: "pool-a", Session: edgeResWin(s), Weekly: edgeResWin(w),
			Models: []core.ModelWindow{{Name: "Fable", Percent: f}}}
	}
	cases := []struct {
		name    string
		a       *core.AccountUsage
		advice  string
		session string
	}{
		{"all 89", mk(89, 89, 89), edgeAdviceRoomy, "account pool-a: session 89%, weekly 89%, fable 89%"},
		{"session 90", mk(90, 10, 10), edgeAdviceOut, "account pool-a: session 90%, weekly 10%, fable 10%"},
		{"weekly 90", mk(10, 90, 10), edgeAdviceOut, "account pool-a: session 10%, weekly 90%, fable 10%"},
		{"fable 90", mk(10, 10, 90), edgeAdviceOut, "account pool-a: session 10%, weekly 10%, fable 90%"},
		{"fable 100", mk(0, 0, 100), edgeAdviceOut, "account pool-a: session 0%, weekly 0%, fable 100%"},
	}
	for _, c := range cases {
		got := resourceBlock(CellContext{}, false, c.a, time.Time{}, edgeResNow)
		l1, l2 := edgeResLines(t, got)
		if want := edgeResHeader + c.session; l1 != want {
			t.Errorf("%s: line one %q, want %q", c.name, l1, want)
		}
		if l2 != c.advice {
			t.Errorf("%s: advice %q, want %q", c.name, l2, c.advice)
		}
	}
}

// Contract: "the Fable window is the first entry of `acct.Models` whose name
// contains `fable` in any case" — a second fable entry is not printed, and an
// unprinted 95% does not drive the advice.
func TestBlindEdgeResourceBlockFirstFableOnlyAnyCase(t *testing.T) {
	a := &core.AccountUsage{Slug: "s1", Models: []core.ModelWindow{
		{Name: "Opus", Percent: 97},
		{Name: "Claude FABLE 5", Percent: 30},
		{Name: "fable-other", Percent: 95},
	}}
	got := resourceBlock(CellContext{}, false, a, time.Time{}, edgeResNow)
	l1, l2 := edgeResLines(t, got)
	if want := edgeResHeader + "account s1: fable 30%"; l1 != want {
		t.Errorf("line one %q, want %q", l1, want)
	}
	if l2 != edgeAdviceRoomy {
		t.Errorf("advice %q, want %q (unprinted windows never count)", l2, edgeAdviceRoomy)
	}
}

// Contract: each window "present only when that window is", and " (stale)"
// appended when `acct.Stale`.
func TestBlindEdgeResourceBlockPartialWindowsAndStale(t *testing.T) {
	cases := []struct {
		a    *core.AccountUsage
		want string
	}{
		{&core.AccountUsage{Slug: "x", Weekly: edgeResWin(40)}, "account x: weekly 40%"},
		{&core.AccountUsage{Slug: "x", Session: edgeResWin(12), Models: []core.ModelWindow{{Name: "fable", Percent: 7}}}, "account x: session 12%, fable 7%"},
		{&core.AccountUsage{Slug: "x", Session: edgeResWin(12), Stale: true}, "account x: session 12% (stale)"},
		{&core.AccountUsage{Slug: "x", Session: edgeResWin(1), Weekly: edgeResWin(2), Models: []core.ModelWindow{{Name: "Fable", Percent: 3}}, Stale: true}, "account x: session 1%, weekly 2%, fable 3% (stale)"},
	}
	for _, c := range cases {
		got := resourceBlock(CellContext{}, false, c.a, time.Time{}, edgeResNow)
		l1, _ := edgeResLines(t, got)
		if want := edgeResHeader + c.want; l1 != want {
			t.Errorf("line one %q, want %q", l1, want)
		}
	}
}

// Contract: job part "`job running <d>`, with `<d>` as `XhYYm` at one hour or
// more and `Ym` below it; omitted when `startedAt` is zero."
func TestBlindEdgeResourceBlockJobDurationFormat(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "job running 0m"},
		{time.Minute, "job running 1m"},
		{59 * time.Minute, "job running 59m"},
		{time.Hour, "job running 1h00m"},
		{time.Hour + 5*time.Minute, "job running 1h05m"},
		{10 * time.Hour, "job running 10h00m"},
		{25*time.Hour + 9*time.Minute, "job running 25h09m"},
		{100*time.Hour + 59*time.Minute, "job running 100h59m"},
	}
	for _, c := range cases {
		got := resourceBlock(CellContext{}, false, nil, edgeResNow.Add(-c.d), edgeResNow)
		l1, l2 := edgeResLines(t, got)
		if want := edgeResHeader + c.want; l1 != want {
			t.Errorf("d=%s: line one %q, want %q", c.d, l1, want)
		}
		if l2 != edgeAdviceRoomy {
			t.Errorf("d=%s: advice %q, want %q", c.d, l2, edgeAdviceRoomy)
		}
	}
}

// Contract: parts in order context, account, job joined by " · "; the
// context advice outranks the account advice.
func TestBlindEdgeResourceBlockOrderAndAdvicePrecedence(t *testing.T) {
	T := edgeResT()
	a := &core.AccountUsage{Slug: "main", Session: edgeResWin(95)}
	got := resourceBlock(edgeResFill(float64(T), edgeResNow), true, a, edgeResNow.Add(-2*time.Hour-3*time.Minute), edgeResNow)
	l1, l2 := edgeResLines(t, got)
	want := edgeResHeader + strings.Join([]string{edgeResCtxPart(T), "account main: session 95%", "job running 2h03m"}, edgeResSeparator)
	if l1 != want {
		t.Errorf("line one %q, want %q", l1, want)
	}
	if l2 != edgeAdviceFull {
		t.Errorf("advice %q, want %q (context outranks account)", l2, edgeAdviceFull)
	}
	// context below the band, account at 90: the account advice
	got = resourceBlock(edgeResFill(float64(T-11), edgeResNow), true, &core.AccountUsage{Slug: "main", Weekly: edgeResWin(90)}, time.Time{}, edgeResNow)
	_, l2 = edgeResLines(t, got)
	if l2 != edgeAdviceOut {
		t.Errorf("advice %q, want %q", l2, edgeAdviceOut)
	}
	// a stale (omitted) context part never yields the context advice even at 100
	got = resourceBlock(edgeResFill(100, edgeResNow.Add(-time.Hour)), true, &core.AccountUsage{Slug: "main", Weekly: edgeResWin(90)}, time.Time{}, edgeResNow)
	l1, l2 = edgeResLines(t, got)
	if l1 != edgeResHeader+"account main: weekly 90%" || l2 != edgeAdviceOut {
		t.Errorf("stale context + account 90: got %q / %q", l1, l2)
	}
}

// --- ResourceContext ---

func edgeResStore(t *testing.T) *store.Store {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	st, err := store.Open(filepath.Join(t.TempDir(), "kraken.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	UseStore(st)
	t.Cleanup(func() { UseStore(nil); st.Close() })
	return st
}

func edgeResSnapshot(t *testing.T, st *store.Store, accts ...core.AccountUsage) {
	t.Helper()
	b, err := json.Marshal(core.UsageSnapshot{FetchedAt: time.Now().UnixMilli(), Accounts: accts})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetKV("usage_snapshot", string(b)); err != nil {
		t.Fatalf("SetKV usage_snapshot: %v", err)
	}
}

func edgeResJob(t *testing.T, st *store.Store, slug, session string, created time.Time) *store.Job {
	t.Helper()
	id, err := st.CreateJob(&store.Job{Slug: slug, State: "working", Session: session, CreatedAt: created.UnixMilli()})
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	j, err := st.GetJobByID(id)
	if err != nil {
		t.Fatalf("GetJobByID: %v", err)
	}
	return j
}

// Contract: "Returns \"\" for a nil store or job."
func TestBlindEdgeResourceContextNilInputs(t *testing.T) {
	st := edgeResStore(t)
	j := edgeResJob(t, st, "nil-in", "sess", time.Now().Add(-time.Hour))
	if got := ResourceContext(nil, j, "sess", time.Now()); got != "" {
		t.Errorf("nil store: %q, want \"\"", got)
	}
	if got := ResourceContext(st, nil, "sess", time.Now()); got != "" {
		t.Errorf("nil job: %q, want \"\"", got)
	}
	if got := ResourceContext(nil, nil, "", time.Now()); got != "" {
		t.Errorf("nil both: %q, want \"\"", got)
	}
}

// Contract: the usage row is "whose `Slug` is the job's bound account (the
// row marked `Current` when the job is unbound)": a bound job whose row is
// missing gets no account part, never the Current row's.
func TestBlindEdgeResourceContextBoundMissingRowNoFallback(t *testing.T) {
	st := edgeResStore(t)
	now := time.Now()
	j := edgeResJob(t, st, "bound-missing", "sess", now.Add(-30*time.Minute))
	if err := st.SetJobAccount(j.ID, "pool-gone", "gone@example.com", now.UnixMilli()); err != nil {
		t.Fatalf("SetJobAccount: %v", err)
	}
	j, _ = st.GetJobByID(j.ID)
	edgeResSnapshot(t, st, core.AccountUsage{Slug: "main", Current: true, Session: edgeResWin(95)})
	got := ResourceContext(st, j, "sess", now)
	if strings.Contains(got, "account") {
		t.Fatalf("bound job with no usage row got an account part:\n%s", got)
	}
	l1, l2 := edgeResLines(t, got)
	if l1 != edgeResHeader+"job running 30m" || l2 != edgeAdviceRoomy {
		t.Fatalf("got %q / %q, want the job part alone with headroom advice", l1, l2)
	}
}

// Contract: an unbound job reads the Current row; with no Current row there
// is no account part.
func TestBlindEdgeResourceContextUnboundNoCurrentRow(t *testing.T) {
	st := edgeResStore(t)
	now := time.Now()
	j := edgeResJob(t, st, "unbound", "sess", now.Add(-time.Hour-time.Minute))
	edgeResSnapshot(t, st, core.AccountUsage{Slug: "pool-a", Session: edgeResWin(95)})
	got := ResourceContext(st, j, "sess", now)
	l1, _ := edgeResLines(t, got)
	if l1 != edgeResHeader+"job running 1h01m" {
		t.Fatalf("line one %q, want the job part alone (no Current row)", l1)
	}
}

// Contract: "Any read that fails drops its part and never returns an error
// text": a corrupt usage snapshot drops the account part.
func TestBlindEdgeResourceContextCorruptSnapshotDropsAccount(t *testing.T) {
	st := edgeResStore(t)
	now := time.Now()
	j := edgeResJob(t, st, "corrupt", "sess", now.Add(-5*time.Minute))
	if err := st.SetKV("usage_snapshot", "{not json"); err != nil {
		t.Fatalf("SetKV: %v", err)
	}
	got := ResourceContext(st, j, "sess", now)
	l1, l2 := edgeResLines(t, got)
	if l1 != edgeResHeader+"job running 5m" || l2 != edgeAdviceRoomy {
		t.Fatalf("got %q / %q, want the job part alone", l1, l2)
	}
}

// Contract: failed reads never surface as error text — a closed store.
func TestBlindEdgeResourceContextClosedStoreNoErrorText(t *testing.T) {
	st := edgeResStore(t)
	now := time.Now()
	j := edgeResJob(t, st, "closed", "sess", now.Add(-7*time.Minute))
	if err := RecordCellContext(st, j.ID, "sess", 50, 200000, 100000); err != nil {
		t.Fatalf("RecordCellContext: %v", err)
	}
	edgeResSnapshot(t, st, core.AccountUsage{Slug: "main", Current: true, Session: edgeResWin(20)})
	st.Close()
	got := ResourceContext(st, j, "sess", now)
	low := strings.ToLower(got)
	for _, bad := range []string{"error", "closed", "sql", "database"} {
		if strings.Contains(low, bad) {
			t.Fatalf("closed store: block carries %q:\n%s", bad, got)
		}
	}
	if strings.Contains(got, "context ") || strings.Contains(got, "account ") {
		t.Fatalf("closed store: a failed read still produced its part:\n%s", got)
	}
}

// Contract: the fill read is "the session's" — another session's fill on the
// same job is not this session's, and a stale fill is dropped.
func TestBlindEdgeResourceContextFillIsPerSessionAndFresh(t *testing.T) {
	st := edgeResStore(t)
	now := time.Now()
	j := edgeResJob(t, st, "fill", "sess-lead", now.Add(-3*time.Minute))
	if err := RecordCellContext(st, j.ID, "sess-other", 88, 200000, 176000); err != nil {
		t.Fatalf("RecordCellContext: %v", err)
	}
	got := ResourceContext(st, j, "sess-lead", now)
	if strings.Contains(got, "context ") {
		t.Fatalf("another session's fill leaked:\n%s", got)
	}
	if err := RecordCellContext(st, j.ID, "sess-lead", 40, 200000, 80000); err != nil {
		t.Fatalf("RecordCellContext: %v", err)
	}
	got = ResourceContext(st, j, "sess-lead", now.Add(6*time.Minute))
	if strings.Contains(got, "context ") {
		t.Fatalf("a fill six minutes old was not dropped:\n%s", got)
	}
}

// --- Recall ---

func edgeResRecall(st *store.Store, slug, session, event string) string {
	return Recall(context.Background(), st, RecallRequest{SessionID: session, Event: event, Slug: slug, Prompt: "go"})
}

// Contract: "A session that is not the job's stamped lead never receives it."
func TestBlindEdgeRecallResourcesNeverToNonLead(t *testing.T) {
	st := edgeResStore(t)
	edgeResJob(t, st, "lead-only", "sess-zeus", time.Now().Add(-time.Hour))
	for _, sess := range []string{"sess-teammate", "sess-thread", "SESS-ZEUS", "sess-zeus-2"} {
		for i := 0; i < 2; i++ {
			if got := edgeResRecall(st, "lead-only", sess, "UserPromptSubmit"); strings.Contains(got, "[kraken resources]") {
				t.Fatalf("non-lead session %q received the resources block:\n%s", sess, got)
			}
		}
	}
}

// Contract: an unstamped job has no lead, so no session receives it.
func TestBlindEdgeRecallResourcesUnstampedJobNobody(t *testing.T) {
	st := edgeResStore(t)
	edgeResJob(t, st, "unstamped", "", time.Now().Add(-time.Hour))
	if got := edgeResRecall(st, "unstamped", "sess-any", "UserPromptSubmit"); strings.Contains(got, "[kraken resources]") {
		t.Fatalf("an unstamped job delivered resources to an arbitrary session:\n%s", got)
	}
}

// Contract: delivered "on every such firing and is not recorded as
// delivered", and is the LAST block.
func TestBlindEdgeRecallResourcesEveryFiringAndLast(t *testing.T) {
	st := edgeResStore(t)
	j := edgeResJob(t, st, "every", "sess-zeus", time.Now().Add(-90*time.Minute))
	if _, err := st.AddFeedback(store.Feedback{JobID: j.ID, JobSlug: "every", Artifact: "00-overview.md", Note: "edge note text"}); err != nil {
		t.Fatalf("AddFeedback: %v", err)
	}
	for i := 0; i < 3; i++ {
		got := edgeResRecall(st, "every", "sess-zeus", "UserPromptSubmit")
		idx := strings.Index(got, "[kraken resources] ")
		if idx < 0 {
			t.Fatalf("firing %d: no resources block:\n%s", i, got)
		}
		if strings.Count(got, "[kraken resources]") != 1 {
			t.Fatalf("firing %d: resources block appears %d times", i, strings.Count(got, "[kraken resources]"))
		}
		tail := got[idx:]
		l1, l2 := edgeResLines(t, tail)
		if !strings.Contains(l1, "job running 1h30m") && !strings.Contains(l1, "job running 1h29m") && !strings.Contains(l1, "job running 1h31m") {
			t.Errorf("firing %d: line one %q lacks the job part", i, l1)
		}
		if l2 != edgeAdviceRoomy {
			t.Errorf("firing %d: advice %q", i, l2)
		}
		if i == 0 {
			// the notes block comes first, separated by a blank line
			if !strings.Contains(got[:idx], "edge note text") {
				t.Errorf("first firing: notes block not ahead of resources:\n%s", got)
			}
			if idx < 2 || got[idx-2:idx] != "\n\n" {
				t.Errorf("first firing: resources block not separated by a blank line:\n%q", got)
			}
		}
	}
}

// Contract: "Every existing obligation of Recall holds": no block rides any
// event other than UserPromptSubmit, a blank session id gets nothing, and a
// cancelled request gets nothing.
func TestBlindEdgeRecallResourcesExistingRefusalsHold(t *testing.T) {
	st := edgeResStore(t)
	edgeResJob(t, st, "refusals", "sess-zeus", time.Now().Add(-time.Hour))
	for _, ev := range []string{"PostToolUse", "Stop", "SessionStart", ""} {
		if got := edgeResRecall(st, "refusals", "sess-zeus", ev); got != "" {
			t.Errorf("event %q: got %q, want \"\"", ev, got)
		}
	}
	if got := edgeResRecall(st, "refusals", "  ", "UserPromptSubmit"); got != "" {
		t.Errorf("blank session: got %q, want \"\"", got)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got := Recall(ctx, st, RecallRequest{SessionID: "sess-zeus", Event: "UserPromptSubmit", Slug: "refusals"})
	if got != "" {
		t.Errorf("cancelled request: got %q, want \"\"", got)
	}
	if got := Recall(context.Background(), nil, RecallRequest{SessionID: "sess-zeus", Event: "UserPromptSubmit", Slug: "refusals"}); got != "" {
		t.Errorf("nil store: got %q, want \"\"", got)
	}
}
