package jobs

// resourcectx_contract_test.go — athena-logic's BLIND tests for 50-contract.md
// (simplify-harness), slice signals: resourceBlock, ResourceContext and the
// Recall delivery. Written from the contract text alone. Dimension: LOGIC
// (stated invariants and happy paths). Boundaries (exactly five minutes,
// exactly ten points, exactly 90) belong to athena-edge.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kraken/internal/core"
	"kraken/internal/store"
)

var contractResNow = time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)

// contractResLines splits a block into its lines, tolerating one trailing
// newline (the contract says "line one … line two" and is silent on a final
// newline).
func contractResLines(t *testing.T, block string) []string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(block, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("block has %d lines, want 2:\n%q", len(lines), block)
	}
	return lines
}

func contractResFill(pct float64, at time.Time) CellContext {
	return CellContext{SessionID: "sess", Pct: pct, Window: 200000, Used: int64(pct * 2000), At: at.UnixMilli()}
}

const (
	contractAdviceHandoff  = "Context is nearly full: finish the current step and hand off."
	contractAdviceOut      = "The account is nearly out: finish fast and start no new fan-out."
	contractAdviceHeadroom = "There is headroom: use it."
)

// Contract: "" when no part applies.
func TestBlindLogicResourceBlockEmptyWhenNothingApplies(t *testing.T) {
	if got := resourceBlock(CellContext{}, false, nil, time.Time{}, contractResNow); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
	// an account row with none of the three windows is no part either
	acct := &core.AccountUsage{Slug: "main", Models: []core.ModelWindow{{Name: "Opus", Percent: 40}}}
	if got := resourceBlock(CellContext{}, false, acct, time.Time{}, contractResNow); got != "" {
		t.Fatalf("windowless account: got %q, want empty", got)
	}
}

// Contract: all three parts, in order context · account · job, then advice.
func TestBlindLogicResourceBlockAllPartsInOrder(t *testing.T) {
	fill := contractResFill(42.4, contractResNow.Add(-time.Minute))
	acct := &core.AccountUsage{
		Slug:    "pool-a",
		Session: &core.UsageWindow{Percent: 12},
		Weekly:  &core.UsageWindow{Percent: 34},
		Models:  []core.ModelWindow{{Name: "Opus", Percent: 77}, {Name: "Fable", Percent: 56}},
	}
	started := contractResNow.Add(-(1*time.Hour + 5*time.Minute))
	lines := contractResLines(t, resourceBlock(fill, true, acct, started, contractResNow))
	want := "[kraken resources] context 42% used (auto-handoff at 75%) · account pool-a: session 12%, weekly 34%, fable 56% · job running 1h05m"
	if lines[0] != want {
		t.Fatalf("line one = %q\nwant       %q", lines[0], want)
	}
	if lines[1] != contractAdviceHeadroom {
		t.Fatalf("advice = %q, want %q", lines[1], contractAdviceHeadroom)
	}
}

// Contract: T is HandoffThreshold() as a whole percent; N is the fill rounded.
func TestBlindLogicResourceBlockContextRoundsAndNamesThreshold(t *testing.T) {
	fill := contractResFill(42.6, contractResNow)
	lines := contractResLines(t, resourceBlock(fill, true, nil, time.Time{}, contractResNow))
	want := "[kraken resources] context 43% used (auto-handoff at 75%)"
	if HandoffThreshold() != 75 {
		t.Fatalf("HandoffThreshold() = %v; this test assumes 75", HandoffThreshold())
	}
	if lines[0] != want {
		t.Fatalf("line one = %q, want %q", lines[0], want)
	}
	if lines[1] != contractAdviceHeadroom {
		t.Fatalf("advice = %q, want headroom", lines[1])
	}
}

// Contract: the context part is omitted when haveFill is false or the fill is
// more than five minutes old.
func TestBlindLogicResourceBlockContextOmittedWhenAbsentOrStale(t *testing.T) {
	started := contractResNow.Add(-42 * time.Minute)
	wantJobOnly := "[kraken resources] job running 42m"

	got := resourceBlock(contractResFill(50, contractResNow), false, nil, started, contractResNow)
	if lines := contractResLines(t, got); lines[0] != wantJobOnly {
		t.Fatalf("haveFill false: line one = %q, want %q", lines[0], wantJobOnly)
	}
	got = resourceBlock(contractResFill(50, contractResNow.Add(-6*time.Minute)), true, nil, started, contractResNow)
	if lines := contractResLines(t, got); lines[0] != wantJobOnly {
		t.Fatalf("6-minute-old fill: line one = %q, want %q", lines[0], wantJobOnly)
	}
	got = resourceBlock(contractResFill(50, contractResNow.Add(-4*time.Minute)), true, nil, started, contractResNow)
	if lines := contractResLines(t, got); lines[0] != "[kraken resources] context 50% used (auto-handoff at 75%) · job running 42m" {
		t.Fatalf("4-minute-old fill: line one = %q, want the context part kept", lines[0])
	}
}

// Contract: each account window appears only when present; the Fable window is
// the FIRST model whose name contains "fable" in any case; " (stale)" when
// Stale.
func TestBlindLogicResourceBlockAccountWindows(t *testing.T) {
	cases := []struct {
		name string
		acct core.AccountUsage
		want string
	}{
		{"session only", core.AccountUsage{Slug: "main", Session: &core.UsageWindow{Percent: 20}},
			"[kraken resources] account main: session 20%"},
		{"weekly only", core.AccountUsage{Slug: "main", Weekly: &core.UsageWindow{Percent: 31}},
			"[kraken resources] account main: weekly 31%"},
		{"fable only, case-insensitive, first wins", core.AccountUsage{Slug: "slot-b", Models: []core.ModelWindow{
			{Name: "Opus", Percent: 80}, {Name: "FABLE 5.2", Percent: 22}, {Name: "fable", Percent: 99}}},
			"[kraken resources] account slot-b: fable 22%"},
		{"session and fable, no weekly", core.AccountUsage{Slug: "slot-c", Session: &core.UsageWindow{Percent: 5},
			Models: []core.ModelWindow{{Name: "Claude Fable", Percent: 60}}},
			"[kraken resources] account slot-c: session 5%, fable 60%"},
		{"stale", core.AccountUsage{Slug: "main", Session: &core.UsageWindow{Percent: 10}, Weekly: &core.UsageWindow{Percent: 11}, Stale: true},
			"[kraken resources] account main: session 10%, weekly 11% (stale)"},
	}
	for _, c := range cases {
		acct := c.acct
		lines := contractResLines(t, resourceBlock(CellContext{}, false, &acct, time.Time{}, contractResNow))
		if lines[0] != c.want {
			t.Errorf("%s: line one = %q\nwant %q", c.name, lines[0], c.want)
		}
		if lines[1] != contractAdviceHeadroom {
			t.Errorf("%s: advice = %q, want headroom", c.name, lines[1])
		}
	}
}

// Contract: job part XhYYm at one hour or more, Ym below it.
func TestBlindLogicResourceBlockJobDuration(t *testing.T) {
	cases := []struct {
		ago  time.Duration
		want string
	}{
		{7 * time.Minute, "job running 7m"},
		{59 * time.Minute, "job running 59m"},
		{1 * time.Hour, "job running 1h00m"},
		{2*time.Hour + 3*time.Minute, "job running 2h03m"},
		{13*time.Hour + 45*time.Minute, "job running 13h45m"},
	}
	for _, c := range cases {
		lines := contractResLines(t, resourceBlock(CellContext{}, false, nil, contractResNow.Add(-c.ago), contractResNow))
		if lines[0] != "[kraken resources] "+c.want {
			t.Errorf("%v ago: line one = %q, want %q", c.ago, lines[0], "[kraken resources] "+c.want)
		}
	}
}

// Contract: the context advice when N is within ten points of T or above it.
func TestBlindLogicResourceBlockAdviceContextNearlyFull(t *testing.T) {
	for _, pct := range []float64{70, 75, 90} {
		lines := contractResLines(t, resourceBlock(contractResFill(pct, contractResNow), true, nil, time.Time{}, contractResNow))
		if lines[1] != contractAdviceHandoff {
			t.Errorf("fill %v: advice = %q, want %q", pct, lines[1], contractAdviceHandoff)
		}
	}
	lines := contractResLines(t, resourceBlock(contractResFill(50, contractResNow), true, nil, time.Time{}, contractResNow))
	if lines[1] != contractAdviceHeadroom {
		t.Errorf("fill 50: advice = %q, want headroom", lines[1])
	}
}

// Contract: the context advice outranks the account advice.
func TestBlindLogicResourceBlockAdviceContextOutranksAccount(t *testing.T) {
	acct := &core.AccountUsage{Slug: "main", Session: &core.UsageWindow{Percent: 97}}
	lines := contractResLines(t, resourceBlock(contractResFill(80, contractResNow), true, acct, time.Time{}, contractResNow))
	if lines[1] != contractAdviceHandoff {
		t.Fatalf("advice = %q, want %q", lines[1], contractAdviceHandoff)
	}
}

// Contract: the account advice when any printed window is 90 or more —
// session, weekly or fable alike — and the context part is not nearly full.
func TestBlindLogicResourceBlockAdviceAccountNearlyOut(t *testing.T) {
	accts := []core.AccountUsage{
		{Slug: "a", Session: &core.UsageWindow{Percent: 95}, Weekly: &core.UsageWindow{Percent: 10}},
		{Slug: "b", Session: &core.UsageWindow{Percent: 10}, Weekly: &core.UsageWindow{Percent: 93}},
		{Slug: "c", Session: &core.UsageWindow{Percent: 10}, Models: []core.ModelWindow{{Name: "Fable", Percent: 100}}},
	}
	for _, a := range accts {
		acct := a
		lines := contractResLines(t, resourceBlock(contractResFill(30, contractResNow), true, &acct, time.Time{}, contractResNow))
		if lines[1] != contractAdviceOut {
			t.Errorf("account %s: advice = %q, want %q", a.Slug, lines[1], contractAdviceOut)
		}
	}
	// an unprinted model window at 99 (not fable) does not count
	acct := &core.AccountUsage{Slug: "d", Session: &core.UsageWindow{Percent: 10}, Models: []core.ModelWindow{{Name: "Opus", Percent: 99}}}
	lines := contractResLines(t, resourceBlock(CellContext{}, false, acct, time.Time{}, contractResNow))
	if lines[1] != contractAdviceHeadroom {
		t.Errorf("unprinted opus window: advice = %q, want headroom", lines[1])
	}
	// a stale fill is no context part, so it cannot claim the handoff advice
	stale := contractResFill(95, contractResNow.Add(-10*time.Minute))
	accHigh := &core.AccountUsage{Slug: "e", Session: &core.UsageWindow{Percent: 91}}
	lines = contractResLines(t, resourceBlock(stale, true, accHigh, time.Time{}, contractResNow))
	if lines[1] != contractAdviceOut {
		t.Errorf("stale full fill + 91%% session: advice = %q, want %q", lines[1], contractAdviceOut)
	}
}

// ---- ResourceContext ----

type contractResWorld struct {
	st  *store.Store
	job *store.Job
}

// contractResSetup opens a store, wires it as the package's active store,
// sandboxes HOME, and writes one usage snapshot both into the store's kv row
// and into ~/.kraken/usage.json (the contract does not say which ResourceContext
// reads, so the fixture makes them agree).
func contractResSetup(t *testing.T, accountSlug string, accounts []core.AccountUsage) contractResWorld {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	st, err := store.Open(filepath.Join(t.TempDir(), "kraken.db"))
	if err != nil {
		t.Fatal(err)
	}
	UseStore(st)
	t.Cleanup(func() { UseStore(nil); st.Close() })

	snap := core.UsageSnapshot{FetchedAt: time.Now().UnixMilli(), Accounts: accounts}
	raw, err := json.Marshal(snap)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetKV("usage_snapshot", string(raw)); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".kraken"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".kraken", "usage.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}

	id, err := st.CreateJob(&store.Job{Slug: "res-job", Repo: "kraken", Body: "b", State: "working", Session: "sess-lead"})
	if err != nil {
		t.Fatal(err)
	}
	if accountSlug != "" {
		if err := st.SetJobAccount(id, accountSlug, accountSlug+"@example.test", time.Now().UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	j, err := st.GetJobByID(id)
	if err != nil {
		t.Fatal(err)
	}
	return contractResWorld{st: st, job: j}
}

func contractResAccounts() []core.AccountUsage {
	return []core.AccountUsage{
		{Slug: "main", Current: true, Session: &core.UsageWindow{Percent: 10}, Weekly: &core.UsageWindow{Percent: 20}},
		{Slug: "pool-a", Session: &core.UsageWindow{Percent: 55}, Weekly: &core.UsageWindow{Percent: 66},
			Models: []core.ModelWindow{{Name: "Fable", Percent: 44}}},
	}
}

// Contract: nil store or nil job → "".
func TestBlindLogicResourceContextNilInputs(t *testing.T) {
	w := contractResSetup(t, "", contractResAccounts())
	if got := ResourceContext(nil, w.job, "sess-lead", time.Now()); got != "" {
		t.Fatalf("nil store: %q", got)
	}
	if got := ResourceContext(w.st, nil, "sess-lead", time.Now()); got != "" {
		t.Fatalf("nil job: %q", got)
	}
}

// Contract: a bound job reads the usage row whose Slug is its account, plus the
// session's fill and the job's creation time, and returns resourceBlock of them.
func TestBlindLogicResourceContextBoundJob(t *testing.T) {
	w := contractResSetup(t, "pool-a", contractResAccounts())
	if err := RecordCellContext(w.st, w.job.ID, "sess-lead", 61, 200000, 122000); err != nil {
		t.Fatal(err)
	}
	fill, ok := ReadCellContext(w.st, w.job.ID, "sess-lead")
	if !ok {
		t.Fatal("fill did not read back")
	}
	now := time.Now()
	accts := contractResAccounts()
	want := resourceBlock(fill, true, &accts[1], time.UnixMilli(w.job.CreatedAt), now)
	got := ResourceContext(w.st, w.job, "sess-lead", now)
	if got != want {
		t.Fatalf("ResourceContext = %q\nwant            %q", got, want)
	}
	if !strings.Contains(got, "account pool-a: session 55%, weekly 66%, fable 44%") || !strings.Contains(got, "context 61% used") {
		t.Fatalf("block lacks the bound row or the fill:\n%s", got)
	}
}

// Contract: an unbound job reads the row marked Current.
func TestBlindLogicResourceContextUnboundJobReadsCurrent(t *testing.T) {
	w := contractResSetup(t, "", contractResAccounts())
	now := time.Now()
	accts := contractResAccounts()
	want := resourceBlock(CellContext{}, false, &accts[0], time.UnixMilli(w.job.CreatedAt), now)
	got := ResourceContext(w.st, w.job, "sess-lead", now)
	if got != want {
		t.Fatalf("ResourceContext = %q\nwant            %q", got, want)
	}
	if !strings.Contains(got, "account main: session 10%, weekly 20%") {
		t.Fatalf("block lacks the current row:\n%s", got)
	}
}

// Contract: the fill is the SESSION's; another session's report is not read.
func TestBlindLogicResourceContextFillIsPerSession(t *testing.T) {
	w := contractResSetup(t, "", contractResAccounts())
	if err := RecordCellContext(w.st, w.job.ID, "sess-other", 88, 200000, 176000); err != nil {
		t.Fatal(err)
	}
	got := ResourceContext(w.st, w.job, "sess-lead", time.Now())
	if strings.Contains(got, "context ") {
		t.Fatalf("another session's fill leaked into the block:\n%s", got)
	}
}

// Contract: a read that fails drops its part — no snapshot at all leaves the
// account part out, never an error text.
func TestBlindLogicResourceContextNoSnapshotDropsAccountPart(t *testing.T) {
	w := contractResSetup(t, "", nil)
	if err := w.st.DeleteKV("usage_snapshot"); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(filepath.Join(os.Getenv("HOME"), ".kraken", "usage.json"))
	now := time.Now()
	want := resourceBlock(CellContext{}, false, nil, time.UnixMilli(w.job.CreatedAt), now)
	if got := ResourceContext(w.st, w.job, "sess-lead", now); got != want {
		t.Fatalf("ResourceContext = %q, want %q", got, want)
	}
}

// ---- Recall ----

func contractResRecall(st *store.Store, slug, session string) string {
	return Recall(context.Background(), st, RecallRequest{SessionID: session, Event: "UserPromptSubmit", Slug: slug, Prompt: "go"})
}

// Contract: on a UserPromptSubmit firing for the lead session the resource
// block is the LAST block, after notes and goals, separated by a blank line.
func TestBlindLogicRecallAppendsResourceBlockLast(t *testing.T) {
	w := contractResSetup(t, "", contractResAccounts())
	if err := RecordCellContext(w.st, w.job.ID, "sess-lead", 30, 200000, 60000); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.AddFeedback(store.Feedback{JobID: w.job.ID, JobSlug: w.job.Slug, Artifact: "00-overview.md", Note: "contract-note-text"}); err != nil {
		t.Fatal(err)
	}
	week, _ := store.GoalPeriods(time.Now())
	if _, err := w.st.AddGoal(store.GoalAdd{Scope: "week", Period: week, Text: "contract-goal-text"}, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}

	got := contractResRecall(w.st, w.job.Slug, "sess-lead")
	rc := ResourceContext(w.st, w.job, "sess-lead", time.Now())
	if rc == "" {
		t.Fatal("ResourceContext is empty for a lead with a fill, a usage row and a start time")
	}
	if !strings.HasSuffix(got, rc) {
		t.Fatalf("Recall does not end with the resource block.\nrecall:\n%s\nblock:\n%s", got, rc)
	}
	head := strings.TrimSuffix(got, rc)
	if !strings.HasSuffix(head, "\n\n") {
		t.Fatalf("no blank line between the earlier blocks and the resource block:\n%q", got)
	}
	iNote := strings.Index(got, "contract-note-text")
	iGoal := strings.Index(got, "contract-goal-text")
	iRes := strings.Index(got, "[kraken resources]")
	if iNote < 0 || iGoal < 0 || iRes < 0 || !(iNote < iGoal && iGoal < iRes) {
		t.Fatalf("order notes(%d) < goals(%d) < resources(%d) broken:\n%s", iNote, iGoal, iRes, got)
	}
}

// Contract: delivered on every lead firing, never recorded as delivered; the
// notes and goals blocks keep their once-only behaviour.
func TestBlindLogicRecallResourceBlockEveryFiring(t *testing.T) {
	w := contractResSetup(t, "", contractResAccounts())
	if _, err := w.st.AddFeedback(store.Feedback{JobID: w.job.ID, JobSlug: w.job.Slug, Note: "once-only-note"}); err != nil {
		t.Fatal(err)
	}
	first := contractResRecall(w.st, w.job.Slug, "sess-lead")
	if !strings.Contains(first, "once-only-note") || !strings.Contains(first, "[kraken resources]") {
		t.Fatalf("first firing lacks the note or the resource block:\n%s", first)
	}
	for i := 0; i < 2; i++ {
		got := contractResRecall(w.st, w.job.Slug, "sess-lead")
		rc := ResourceContext(w.st, w.job, "sess-lead", time.Now())
		if strings.Contains(got, "once-only-note") {
			t.Fatalf("firing %d repeated a delivered note:\n%s", i+2, got)
		}
		if strings.TrimLeft(got, "\n") != rc {
			t.Fatalf("firing %d = %q, want exactly the resource block %q", i+2, got, rc)
		}
	}
}

// Contract: a session that is not the job's stamped lead never receives it.
func TestBlindLogicRecallResourceBlockLeadOnly(t *testing.T) {
	w := contractResSetup(t, "", contractResAccounts())
	if err := RecordCellContext(w.st, w.job.ID, "sess-teammate", 40, 200000, 80000); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if got := contractResRecall(w.st, w.job.Slug, "sess-teammate"); strings.Contains(got, "[kraken resources]") {
			t.Fatalf("a non-lead session received the resource block:\n%s", got)
		}
	}
	if got := contractResRecall(w.st, w.job.Slug, "sess-lead"); !strings.Contains(got, "[kraken resources]") {
		t.Fatalf("the lead did not receive the resource block:\n%s", got)
	}
}
