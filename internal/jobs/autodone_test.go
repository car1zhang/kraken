package jobs

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"kraken/internal/core"
	"kraken/internal/store"
)

// autodone_test.go — the auto-done pass (autodone.go): the transcript read,
// the guard ladder, the pass over the daemon's clock, and the link a firing
// leaves between a job and its row.

const (
	adPrompt    = `{"type":"user","message":{"role":"user","content":"run the pass"}}`
	adAssistant = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"done, nothing to change"}]}}`
	adToolUse   = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{}}]}}`
	adToolRes   = `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`
	adSteer     = `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"also check the other repo"}]}}`
	adCommand   = `{"type":"user","message":{"role":"user","content":"<command-name>/color</command-name>"}}`
	adNotice    = `{"type":"user","message":{"role":"user","content":"<task-notification>x</task-notification>"}}`
	adMeta      = `{"type":"user","isMeta":true,"message":{"role":"user","content":"caveat text"}}`
	adCompact   = `{"type":"user","isCompactSummary":true,"message":{"role":"user","content":"This session is being continued"}}`
	adSidechain = `{"type":"user","isSidechain":true,"message":{"role":"user","content":"subagent prompt"}}`
	// the shapes kraken's own traffic takes in a real lead transcript
	adTeammate  = `{"type":"user","message":{"role":"user","content":"Another Claude session sent a message:\n<teammate-message teammate_id=\"athena-logic\">done</teammate-message>"}}`
	adStall     = `{"type":"user","message":{"role":"user","content":"you stalled (zeus hit an API error: overloaded). Continue where you left off."}}`
	adPRWatch   = `{"type":"user","message":{"role":"user","content":"[kraken pr-watch — automated notice, not the operator] checks failed"}}`
	adCompactIn = `{"type":"user","message":{"role":"user","content":"/compact Keep one sentence: the handoff doc"}}`
	adFallback  = `{"type":"user","message":{"role":"user","content":"kraken: this account's Fable usage ran out; continue on this model"}}`
	adInterrupt = `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user]"}]}}`
	// a record Claude Code writes itself when a turn dies before the agent answers
	adSynthetic = `{"type":"assistant","isApiErrorMessage":true,"message":{"role":"assistant","model":"<synthetic>","content":[{"type":"text","text":"the client could not sign in"}]}}`
)

func adTranscript(t *testing.T, lines ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "lead.jsonl")
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLeadTranscriptShape(t *testing.T) {
	cases := []struct {
		name    string
		lines   []string
		prompts int
		ended   bool
	}{
		{"one prompt, finished turn", []string{adPrompt, adToolUse, adToolRes, adAssistant}, 1, true},
		{"prompt with no answer yet", []string{adPrompt}, 1, false},
		{"a second typed prompt, answered", []string{adPrompt, adAssistant, adSteer, adAssistant}, 2, true},
		{"a second typed prompt, unanswered", []string{adPrompt, adAssistant, adSteer}, 2, false},
		{"tag-wrapped, meta, compaction and sidechain records are not prompts",
			[]string{adPrompt, adAssistant, adCommand, adNotice, adMeta, adCompact, adSidechain}, 1, true},
		{"a turn that stops on a tool call is still open", []string{adPrompt, adAssistant, adToolUse}, 1, false},
		{"a turn that stops on a tool result is still open", []string{adPrompt, adToolUse, adToolRes}, 1, false},
		{"teammate reports and kraken's own nudges are not prompts",
			[]string{adPrompt, adAssistant, adTeammate, adAssistant, adStall, adAssistant, adPRWatch, adAssistant, adCompactIn, adFallback, adAssistant}, 1, true},
		{"an interrupt is a person's doing", []string{adPrompt, adToolUse, adInterrupt}, 2, false},
		{"an unparseable line is skipped", []string{adPrompt, "{not json", adAssistant}, 1, true},
		{"a turn that dies on a client-written record is still open", []string{adPrompt, adSynthetic}, 1, false},
		{"an answer after a client-written record still ends the turn", []string{adPrompt, adSynthetic, adAssistant}, 1, true},
		{"a client-written record after a finished turn reopens it", []string{adPrompt, adAssistant, adSynthetic}, 1, false},
		{"empty file", nil, 0, false},
	}
	for _, c := range cases {
		prompts, ended, err := leadTranscriptShape(adTranscript(t, c.lines...))
		if err != nil || prompts != c.prompts || ended != c.ended {
			t.Errorf("%s: got (%d, %v, %v), want (%d, %v, nil)", c.name, prompts, ended, err, c.prompts, c.ended)
		}
	}
	if _, _, err := leadTranscriptShape(filepath.Join(t.TempDir(), "absent.jsonl")); err == nil {
		t.Error("a missing transcript read as readable")
	}
	if _, _, err := leadTranscriptShape(""); err == nil {
		t.Error("an empty path read as readable")
	}
}

// adEnv is a store holding one blocked job fired by one periodic row with
// the setting on, a zeus peer for it, and every seam of the pass recorded.
type adEnv struct {
	st      *store.Store
	j       *Job
	row     store.PeriodicJob
	all     []*core.Peer
	d       *daemonState
	done    []string // outcomes DoneJob was called with
	doneErr error
	health  string
	work    string // what the worktree check reports
	workErr error
	blocked []string // slugs the held-back blocked notification went out for
	notices []string
}

func newADEnv(t *testing.T, transcript ...string) *adEnv {
	t.Helper()
	e := &adEnv{st: useTestStore(t), d: newDaemon()}
	id, err := e.st.CreatePeriodicJob(&store.PeriodicJob{Name: "triage", Prefix: "triage", Template: "t", Enabled: true, AutoDone: true})
	if err != nil {
		t.Fatal(err)
	}
	e.row = store.PeriodicJob{ID: id, Name: "triage"}
	mustCreateJob(t, e.st, store.Job{Slug: "triage-2026-12-03", State: "blocked", Body: "spec"})
	e.j = loadedJob(t, "triage-2026-12-03")
	linkPeriodicJob(e.st, e.j, id)
	e.all = []*core.Peer{{TmuxSession: CellSession(e.j), Name: ZeusName(e.j), Agent: "claude", Pane: "%1", Status: "waiting"}}
	if transcript == nil {
		transcript = []string{adPrompt, adAssistant}
	}
	path := adTranscript(t, transcript...)

	prevDone, prevHealth, prevTr, prevNotify, prevBlocked, prevWork := autoDoneDone, autoDoneHealth, autoDoneTranscript, autoDoneNotify, autoDoneBlocked, autoDoneWork
	t.Cleanup(func() {
		autoDoneDone, autoDoneHealth, autoDoneTranscript, autoDoneNotify, autoDoneBlocked, autoDoneWork = prevDone, prevHealth, prevTr, prevNotify, prevBlocked, prevWork
	})
	autoDoneWork = func(*Job) (string, error) { return e.work, e.workErr }
	autoDoneDone = func(j *Job, outcome string) ([]string, error) {
		e.done = append(e.done, outcome)
		return nil, e.doneErr
	}
	autoDoneHealth = func(*Job, []*core.Peer) string { return e.health }
	autoDoneTranscript = func(*Job, []*core.Peer) string { return path }
	autoDoneNotify = func(title, msg string) { e.notices = append(e.notices, title+": "+msg) }
	autoDoneBlocked = func(j *Job) { e.blocked = append(e.blocked, j.Slug) }
	return e
}

// pass is one tick at `at` that reads the job as a live blocked cell: the
// track, then the pass.
func (e *adEnv) pass(at time.Time) {
	e.d.autoDoneTrack(e.j, "blocked", true, at)
	e.d.autoDonePass([]*Job{e.j}, e.all, at)
}

func (e *adEnv) linked() bool {
	return periodicRowForJob(e.st, e.j) != nil
}

func TestAutoDoneDecide(t *testing.T) {
	type tc struct {
		name   string
		lines  []string
		mutate func(e *adEnv)
		want   autoDoneVerdict
		reason string // substring of the reason; "" for a go
	}
	cases := []tc{
		{name: "a clean stop with no PR", want: autoDoneGo},
		{name: "a PR on the record", mutate: func(e *adEnv) { e.j.PRs = []JobPR{{URL: "https://github.com/o/r/pull/1"}} }, want: autoDoneLeave, reason: "PR"},
		{name: "on hold", mutate: func(e *adEnv) { e.j.FrozenAt = 5 }, want: autoDoneLeave, reason: "hold"},
		{name: "an open question row", mutate: func(e *adEnv) {
			if err := e.st.UpsertQuestion(e.j.ID, store.DocQuestion{QID: "Q1", Text: "which?", Importance: "P1"}); err != nil {
				panic(err)
			}
		}, want: autoDoneLeave, reason: "Q1"},
		{name: "an answered question row does not hold it", mutate: func(e *adEnv) {
			if err := e.st.UpsertQuestion(e.j.ID, store.DocQuestion{QID: "Q1", Text: "which?", Importance: "P0"}); err != nil {
				panic(err)
			}
			if err := e.st.AnswerQuestion(e.j.ID, "Q1", "the first", "2026-12-03T09:00:00Z"); err != nil {
				panic(err)
			}
		}, want: autoDoneGo},
		{name: "no lead in the cell", mutate: func(e *adEnv) { e.all = nil }, want: autoDoneWait, reason: "lead is not running"},
		{name: "a dialog in the pane", mutate: func(e *adEnv) { e.all[0].Status = "question" }, want: autoDoneWait, reason: "dialog"},
		{name: "a background task", mutate: func(e *adEnv) { e.all[0].Tasks = []core.Task{{}} }, want: autoDoneWait, reason: "background task"},
		{name: "an unhealthy cell", mutate: func(e *adEnv) { e.health = "api error" }, want: autoDoneWait, reason: "unhealthy"},
		{name: "a codex job", mutate: func(e *adEnv) { e.j.Agent = "codex"; e.all[0].Agent = "codex" }, want: autoDoneLeave, reason: "codex"},
		{name: "prompted again after it started", lines: []string{adPrompt, adAssistant, adSteer, adAssistant}, want: autoDoneLeave, reason: "prompted again"},
		{name: "a turn still open", lines: []string{adPrompt}, want: autoDoneWait, reason: "not finished"},
		{name: "a second prompt outranks an open turn", lines: []string{adPrompt, adToolUse, adInterrupt}, want: autoDoneLeave, reason: "prompted again"},
		{name: "kraken's own nudges do not make it the operator's", lines: []string{adPrompt, adAssistant, adStall, adTeammate, adAssistant}, want: autoDoneGo},
		{name: "uncommitted changes in the worktree", mutate: func(e *adEnv) { e.work = "its worktree has uncommitted changes" }, want: autoDoneLeave, reason: "uncommitted"},
		{name: "a worktree that cannot be checked", mutate: func(e *adEnv) { e.workErr = errors.New("no worktree") }, want: autoDoneWait, reason: "could not be checked"},
		{name: "an ask thread mid-answer", mutate: func(e *adEnv) {
			row, err := e.st.AddThreadNext(store.Thread{JobID: e.j.ID, Title: "ask", SessionID: "s-ask", State: "live", Kind: "headless"})
			if err != nil {
				panic(err)
			}
			if err := e.st.ClaimThreadAnswering(e.j.ID, row.TID); err != nil {
				panic(err)
			}
		}, want: autoDoneWait, reason: "side thread"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := newADEnv(t, c.lines...)
			if c.mutate != nil {
				c.mutate(e)
			}
			got, reason := autoDoneDecide(e.j, e.all)
			if got != c.want {
				t.Fatalf("verdict = %d (%q), want %d", got, reason, c.want)
			}
			if c.reason == "" && reason != "" {
				t.Fatalf("a go carried a reason: %q", reason)
			}
			if !strings.Contains(reason, c.reason) {
				t.Fatalf("reason = %q, want it to mention %q", reason, c.reason)
			}
		})
	}
}

func TestAutoDoneDecideUnreadableTranscriptWaits(t *testing.T) {
	e := newADEnv(t)
	autoDoneTranscript = func(*Job, []*core.Peer) string { return filepath.Join(t.TempDir(), "absent.jsonl") }
	if got, reason := autoDoneDecide(e.j, e.all); got != autoDoneWait {
		t.Fatalf("verdict = %d (%q), want a wait: an unreadable transcript is not evidence of a clean stop", got, reason)
	}
}

func TestAutoDoneDecideUnresolvedLimitHitWaits(t *testing.T) {
	e := newADEnv(t)
	if _, err := RecordLimitHitMirror(e.j, "rate_limit", "usage limit reached", "", "", time.Now()); err != nil {
		t.Fatal(err)
	}
	if got, reason := autoDoneDecide(e.j, e.all); got != autoDoneWait || !strings.Contains(reason, "usage limit") {
		t.Fatalf("verdict = %d (%q), want a wait on the usage limit", got, reason)
	}
}

var adT0 = time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)

func TestAutoDonePassWaitsOutTheSettleWindowThenMarksDone(t *testing.T) {
	e := newADEnv(t)
	e.d.AutoDoneHeld[e.j.ID] = true
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)

	e.pass(adT0.Add(autoDoneSettle - time.Second))
	if len(e.done) != 0 {
		t.Fatalf("marked done %v before the settle window passed", e.done)
	}
	// a later blocked tick must not restart the clock
	e.d.autoDoneTrack(e.j, "blocked", true, adT0.Add(time.Minute))

	e.pass(adT0.Add(autoDoneSettle))
	if len(e.done) != 1 || e.done[0] != autoDoneOutcome {
		t.Fatalf("DoneJob calls = %v, want one with outcome %q", e.done, autoDoneOutcome)
	}
	if e.linked() {
		t.Error("the job is still linked to its row after the auto-done; a reactivation would be auto-done again")
	}
	if len(e.blocked) != 0 || len(e.notices) != 0 {
		t.Errorf("an auto-done notified: blocked %v, notices %v", e.blocked, e.notices)
	}
	e.pass(adT0.Add(autoDoneSettle + time.Minute))
	if len(e.done) != 1 {
		t.Fatalf("DoneJob called %d times, want once", len(e.done))
	}
}

func TestAutoDoneTrackDropsTheClockOffBlocked(t *testing.T) {
	e := newADEnv(t)
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)
	for _, c := range []struct {
		st   string
		live bool
	}{{"working", true}, {"blocked", false}} {
		e.d.autoDoneTrack(e.j, "blocked", true, adT0)
		e.d.autoDoneTrack(e.j, c.st, c.live, adT0.Add(time.Minute))
		if e.d.AutoDone[e.j.ID] != nil {
			t.Fatalf("the clock survived a %s reading (live %v)", c.st, c.live)
		}
	}
	// the stretch restarts: a job blocked again is measured from the new block
	e.d.autoDoneTrack(e.j, "blocked", true, adT0.Add(10*time.Minute))
	e.pass(adT0.Add(10*time.Minute + autoDoneSettle - time.Second))
	if len(e.done) != 0 {
		t.Fatal("the settle window was measured from an earlier blocked stretch")
	}
	// a blocked reading the row has not caught up with is not tracked
	delete(e.d.AutoDone, e.j.ID)
	e.j.State = "working"
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)
	if e.d.AutoDone[e.j.ID] != nil {
		t.Fatal("a job whose row still reads working was put on the clock")
	}
}

func TestAutoDonePassLeavesAJobWhoseRowHasTheSettingOff(t *testing.T) {
	e := newADEnv(t)
	if err := e.st.SetPeriodicAutoDone("triage", false); err != nil {
		t.Fatal(err)
	}
	e.d.AutoDoneHeld[e.j.ID] = true // held back while the setting was still on
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)
	e.pass(adT0.Add(autoDoneSettle))
	if len(e.done) != 0 {
		t.Fatalf("marked done %v with the row's setting off", e.done)
	}
	if len(e.blocked) != 1 {
		t.Fatalf("held-back blocked notifications sent = %v, want one", e.blocked)
	}
	if !e.linked() {
		t.Error("the link was consumed: switching the setting back on could not reach this job")
	}
	// switched on while the job still sits blocked: the next tick takes it
	if err := e.st.SetPeriodicAutoDone("triage", true); err != nil {
		t.Fatal(err)
	}
	later := adT0.Add(autoDoneSettle + 15*time.Second)
	e.d.autoDoneTrack(e.j, "blocked", true, later)
	e.pass(later)
	if len(e.done) != 1 || len(e.blocked) != 1 {
		t.Fatalf("after switching the setting on: done %v, blocked notifications %v; want one done and no second notification", e.done, e.blocked)
	}
}

// The pass acts only on an entry this tick's loop reached: a job the loop
// bailed on (its repo stopped resolving, its state write failed) keeps a
// clock from an earlier tick, which says nothing about now.
func TestAutoDonePassSkipsAnEntryThisTickDidNotReach(t *testing.T) {
	e := newADEnv(t)
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)
	e.d.autoDonePass([]*Job{e.j}, e.all, adT0.Add(autoDoneSettle))
	if len(e.done) != 0 {
		t.Fatalf("marked done %v on a clock the tick did not refresh", e.done)
	}
}

// After a restart a blocked candidate is found with no notification on
// record; the track holds it, so a job the pass leaves is still announced.
func TestAutoDoneTrackHoldsACandidateFoundAlreadyBlocked(t *testing.T) {
	e := newADEnv(t)
	e.j.PRs = nil
	e.work = "its worktree has uncommitted changes"
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)
	if !e.d.AutoDoneHeld[e.j.ID] {
		t.Fatal("a candidate found already blocked was not held")
	}
	at := adT0.Add(autoDoneSettle)
	e.d.autoDoneTrack(e.j, "blocked", true, at)
	e.pass(at)
	if len(e.blocked) != 1 {
		t.Fatalf("blocked notifications = %v, want one for the job left blocked", e.blocked)
	}

	// a job already told about, and a job no row fired, are not held
	told := newADEnv(t)
	told.d.Notified["blocked:"+told.j.Slug] = 1
	told.d.autoDoneTrack(told.j, "blocked", true, adT0)
	if told.d.AutoDoneHeld[told.j.ID] {
		t.Fatal("a job already notified was held again")
	}
	plain := newADEnv(t)
	unlinkPeriodicJob(plain.st, plain.j)
	plain.d.autoDoneTrack(plain.j, "blocked", true, adT0)
	if plain.d.AutoDoneHeld[plain.j.ID] {
		t.Fatal("an ordinary job was held")
	}
}

func TestHoldForAutoDone(t *testing.T) {
	e := newADEnv(t)
	if !e.d.holdForAutoDone(e.j, false) {
		t.Fatal("a candidate's blocked notification was not held")
	}
	if e.d.holdForAutoDone(e.j, true) {
		t.Fatal("held under --mirror, where no pass would ever send it")
	}
	e.j.PRs = []JobPR{{URL: "u"}}
	if e.d.holdForAutoDone(e.j, false) {
		t.Fatal("held for a job with a PR")
	}
}

// Done by anyone, and reactivation, both end the job's tie to its row: a job
// brought back is never torn down by the pass.
func TestDoneAndReactivateUnlinkTheJob(t *testing.T) {
	st := contractMREnv(t)
	id, err := st.CreatePeriodicJob(&store.PeriodicJob{Name: "triage", Prefix: "triage", Template: "t", Enabled: true, AutoDone: true})
	if err != nil {
		t.Fatal(err)
	}
	row := mustCreateJob(t, st, store.Job{Slug: "triage-done", Repo: "kraken", Body: "x", State: "blocked"})
	j := LoadJobBySlug(row.Slug)
	linkPeriodicJob(st, j, id)
	if _, err := DoneJob(j, "accepted"); err != nil {
		t.Fatalf("DoneJob: %v", err)
	}
	if periodicRowForJob(st, j) != nil {
		t.Fatal("a job marked done by hand is still linked to its row")
	}

	// a link that survived some other way is dropped by the reactivation,
	// before anything that can refuse it
	linkPeriodicJob(st, j, id)
	_ = ReactivateJob(j, "", "") // refuses: no recorded session
	if periodicRowForJob(st, j) != nil {
		t.Fatal("a reactivated job is still linked to its row")
	}
}

func TestWorktreeWork(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	write("a.txt", "one\n")
	run("add", "a.txt")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "cell")

	if got, err := worktreeWork(repo, repo, "main"); err != nil || got != "" {
		t.Fatalf("a clean checkout at its base = %q, %v; want nothing", got, err)
	}
	// what kraken itself writes into a cell is not the job's work
	write(".claude/settings.json", "{}\n")
	if got, err := worktreeWork(repo, repo, "main"); err != nil || got != "" {
		t.Fatalf("kraken's own settings file = %q, %v; want nothing", got, err)
	}
	write("b.txt", "new\n")
	if got, err := worktreeWork(repo, repo, "main"); err != nil || !strings.Contains(got, "uncommitted") {
		t.Fatalf("an untracked file = %q, %v; want uncommitted changes", got, err)
	}
	run("add", "b.txt")
	run("commit", "-q", "-m", "work")
	if got, err := worktreeWork(repo, repo, "main"); err != nil || !strings.Contains(got, "1 commit") {
		t.Fatalf("a commit ahead of base = %q, %v; want it counted", got, err)
	}
	if _, err := worktreeWork(repo, repo, "no-such-ref"); err == nil {
		t.Fatal("an unknown base read as no work")
	}
	if _, err := worktreeWork(repo, filepath.Join(repo, "absent"), "main"); err == nil {
		t.Fatal("a missing checkout read as no work")
	}
}

func TestAutoDonePassIgnoresAJobNoRowFired(t *testing.T) {
	e := newADEnv(t)
	if err := e.st.DeleteKV(periodicJobKey(e.j.ID)); err != nil {
		t.Fatal(err)
	}
	if autoDoneCandidate(e.st, e.j) {
		t.Fatal("a job with no link read as a candidate")
	}
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)
	e.pass(adT0.Add(autoDoneSettle))
	if len(e.done) != 0 || len(e.blocked) != 0 {
		t.Fatalf("an ordinary job was touched: done %v, blocked notifications %v", e.done, e.blocked)
	}
}

func TestAutoDonePassFinalRefusalConsumesTheLinkAndTellsOnce(t *testing.T) {
	e := newADEnv(t)
	e.j.PRs = []JobPR{{URL: "https://github.com/o/r/pull/1"}}
	e.d.AutoDoneHeld[e.j.ID] = true
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)
	for i := 0; i < 3; i++ {
		e.pass(adT0.Add(autoDoneSettle + time.Duration(i)*time.Minute))
	}
	if len(e.done) != 0 {
		t.Fatalf("a job with a PR was marked done: %v", e.done)
	}
	if len(e.blocked) != 1 {
		t.Fatalf("blocked notifications = %v, want exactly one", e.blocked)
	}
	if e.linked() {
		t.Error("a final refusal left the link; the job would be looked at again on its next stop")
	}
}

func TestAutoDonePassWaitKeepsAskingAndTellsOnce(t *testing.T) {
	e := newADEnv(t)
	e.health = "api error"
	e.d.AutoDoneHeld[e.j.ID] = true
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)
	e.pass(adT0.Add(autoDoneSettle))
	e.pass(adT0.Add(autoDoneSettle + 15*time.Second))
	if len(e.done) != 0 || len(e.blocked) != 1 || !e.linked() {
		t.Fatalf("while waiting: done %v, blocked notifications %v, linked %v; want none, one, true", e.done, e.blocked, e.linked())
	}
	e.health = ""
	e.pass(adT0.Add(autoDoneSettle + 30*time.Second))
	if len(e.done) != 1 {
		t.Fatalf("the wait cleared but the job was not marked done: %v", e.done)
	}
}

func TestAutoDonePassDoesNotTellAJobNothingWasHeldBackFor(t *testing.T) {
	e := newADEnv(t)
	e.health = "api error"
	// no AutoDoneHeld mark, and a notification already on record: the job
	// was told at its block
	e.d.Notified["blocked:"+e.j.Slug] = adT0.Unix()
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)
	e.pass(adT0.Add(autoDoneSettle))
	if len(e.blocked) != 0 {
		t.Fatalf("blocked notifications = %v, want none", e.blocked)
	}
}

func TestAutoDonePassFailedDoneNotifiesAndDoesNotRetry(t *testing.T) {
	e := newADEnv(t)
	e.doneErr = errors.New("worktree busy")
	e.d.AutoDoneHeld[e.j.ID] = true
	e.d.autoDoneTrack(e.j, "blocked", true, adT0)
	e.pass(adT0.Add(autoDoneSettle))
	e.pass(adT0.Add(autoDoneSettle + time.Minute))
	if len(e.done) != 1 {
		t.Fatalf("DoneJob attempts = %d, want one", len(e.done))
	}
	if len(e.notices) != 1 || !strings.Contains(e.notices[0], "worktree busy") {
		t.Fatalf("notices = %v, want one carrying the error", e.notices)
	}
	if len(e.blocked) != 0 {
		t.Errorf("the failure notice was followed by a blocked notification: %v", e.blocked)
	}
}

func TestAutoDoneCandidate(t *testing.T) {
	e := newADEnv(t)
	if !autoDoneCandidate(e.st, e.j) {
		t.Fatal("a linked job with the setting on and no PR is not a candidate")
	}
	e.j.PRs = []JobPR{{URL: "u"}}
	if autoDoneCandidate(e.st, e.j) {
		t.Fatal("a job with a PR is a candidate")
	}
	e.j.PRs = nil
	e.j.FrozenAt = 1
	if autoDoneCandidate(e.st, e.j) {
		t.Fatal("a job on hold is a candidate")
	}
	e.j.FrozenAt = 0
	if err := e.st.DeletePeriodicJob("triage"); err != nil {
		t.Fatal(err)
	}
	if autoDoneCandidate(e.st, e.j) {
		t.Fatal("a job whose row was removed is a candidate")
	}
}

// A scheduled firing and a manual run both leave the job linked to the row
// that fired it; the link is what the pass reads the setting through.
func TestPeriodicFiringsLinkTheJobToItsRow(t *testing.T) {
	st := periodicContractEnv(t)
	now := periodicContractAt(2026, time.December, 3, 10, 0)
	row := periodicContractSeed(t, st, store.PeriodicJob{
		Name: "triage", Prefix: "triage", Template: periodicContractTemplate,
		AtMinute: 9 * 60, Enabled: true, AutoDone: true,
	})
	starter := &periodicContractStarter{answer: true}
	periodicPass(now, starter.start)
	if len(starter.calls) != 1 {
		t.Fatalf("scheduled firing started %d jobs, want 1", len(starter.calls))
	}
	if raw, err := st.GetKV(periodicJobKey(starter.calls[0].ID)); err != nil || raw != strconv.FormatInt(row.ID, 10) {
		t.Fatalf("scheduled job's link = %q, %v; want row id %d", raw, err, row.ID)
	}
	if !autoDoneCandidate(st, starter.calls[0]) {
		t.Fatal("the fired job is not an auto-done candidate")
	}

	submitted := periodicContractSubmits(t, nil)
	if _, err := RunPeriodicNow("triage", now); err != nil {
		t.Fatal(err)
	}
	if len(*submitted) != 1 {
		t.Fatalf("run now submitted %d jobs, want 1", len(*submitted))
	}
	if got := periodicRowForJob(st, (*submitted)[0]); got == nil || got.ID != row.ID {
		t.Fatalf("manual run's row = %+v, want row id %d", got, row.ID)
	}
}

func TestSetPeriodicAutoDoneCoversTheDreamRow(t *testing.T) {
	st := periodicContractEnv(t)
	now := periodicContractAt(2026, time.December, 3, 10, 0)
	p, err := SetPeriodicAutoDone("Dream", true, now)
	if err != nil || !p.AutoDone || p.Name != PeriodicBuiltinDream {
		t.Fatalf("SetPeriodicAutoDone on the unseeded dream row = %+v, %v", p, err)
	}
	if got := periodicContractRowNamed(t, st, PeriodicBuiltinDream); !got.AutoDone || !got.Enabled {
		t.Fatalf("stored dream row = %+v, want auto-done on and still enabled", *got)
	}
	if _, err := SetPeriodicAutoDone("ghost", true, now); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a missing row = %v, want ErrNotFound", err)
	}
}
