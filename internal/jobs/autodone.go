package jobs

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"kraken/internal/core"
	"kraken/internal/store"
)

// autodone.go — a periodic row's auto-done setting (store.PeriodicJob.AutoDone,
// schema v43): a job the row fired is marked done by the daemon, with no
// click on the board, when its cell stops having opened no PR. It is for
// rows whose jobs usually end with nothing to accept (a dream night with no
// hardening, a triage round that found nothing), so they stop piling up in
// the blocked column.
//
// The daemon does what the board's Done action does (DoneJob), teardown and
// all, so it only acts on a stop that reads as the job finishing by itself
// with nothing to keep. A job with a PR, uncommitted changes or commits in
// its worktree, an open question, a hold mark, or a prompt typed into it
// after its first one, and any codex job, is left blocked for the operator,
// with the blocked notification it would have had anyway. A job whose pane
// shows a dialog, whose lead is gone or mid-turn, or which is held up by a
// stall, a usage limit, a background task or an ask thread still answering
// is not marked done yet; the pass asks again on the next tick.

// periodicJobKVPrefix + <job id> is the kv row linking a job to the periodic
// row that fired it: the value is the row's id in decimal. Keyed on the
// immutable job id like every per-job kv row. Written at the firing and
// deleted when the pass leaves the job to the operator, when the job is
// marked done by anyone (DoneJob) and when it is reactivated, so a job that
// comes back is an ordinary job.
const periodicJobKVPrefix = "periodic_job:"

// autoDoneSettle is how long a job must have read blocked, tick after tick,
// before the pass looks at it. It covers the daemon's own nudges (an API
// stall is retried inside this window) and gives a PR opened in the last
// seconds of the turn time to reach the job's record.
const autoDoneSettle = 2 * time.Minute

// autoDoneOutcome is the outcome DoneJob stamps, where the board's own Done
// stamps "accepted".
const autoDoneOutcome = "auto-done"

// The pass's contacts with a live cell and with the operator; tests replace
// them.
var (
	autoDoneDone       = DoneJob
	autoDoneHealth     = CellHealth
	autoDoneTranscript = zeusTranscriptPath
	autoDoneNotify     = notify
	autoDoneBlocked    = notifyBlocked
	autoDoneWork       = cellWork
)

// autoDoneWatch is one job's entry in daemonState.AutoDone.
type autoDoneWatch struct {
	since   time.Time // the first tick of this unbroken blocked stretch
	seen    time.Time // the last tick that read the job as a live blocked cell
	settled bool      // the pass has given its final answer for this stretch
	waited  bool      // a wait has been logged for this stretch, so it logs once
}

// cellWork says what j's worktree holds that a teardown would discard or
// strand: "" for a clean checkout with no commit of its own. An error means
// the question could not be answered.
func cellWork(j *Job) (string, error) {
	repo, err := ResolveRepo(j.Repo)
	if err != nil {
		return "", err
	}
	wt := ExistingWorktree(j, repo)
	if wt == "" {
		return "", errors.New("no worktree")
	}
	base := j.Base
	if base == "" {
		base = "origin/main"
		if !refExists(repo, base) {
			base = "main"
		}
	}
	return worktreeWork(repo, wt, base)
}

// worktreeWork is cellWork for a resolved checkout. Uncommitted changes are
// read through worktreeDirty, so the files kraken itself writes into every
// cell do not count; commits are counted against base as last fetched, with
// no fetch of its own.
func worktreeWork(repo, wt, base string) (string, error) {
	dirt, err := worktreeDirty(repo, wt)
	if err != nil {
		return "", fmt.Errorf("git status: %w", err)
	}
	if dirt != "" {
		return "its worktree has uncommitted changes", nil
	}
	ahead, err := exec.Command("git", "-C", wt, "rev-list", "--count", base+"..HEAD").Output()
	if err != nil {
		return "", fmt.Errorf("git rev-list: %w", err)
	}
	if n := strings.TrimSpace(string(ahead)); n != "0" {
		return "its branch has " + n + " commit(s) and no PR", nil
	}
	return "", nil
}

func periodicJobKey(jobID int64) string {
	return periodicJobKVPrefix + strconv.FormatInt(jobID, 10)
}

// linkPeriodicJob records that row fired j. Best-effort: a job whose link did
// not save is simply never auto-done.
func linkPeriodicJob(st *store.Store, j *Job, rowID int64) {
	if st == nil || j == nil || j.ID == 0 || rowID == 0 {
		return
	}
	if err := st.SetKV(periodicJobKey(j.ID), strconv.FormatInt(rowID, 10)); err != nil {
		dlogErr("periodic: linking %s to its row failed: %v", j.Slug, err)
	}
}

// periodicRowForJob returns the periodic row that fired j, or nil when j was
// not fired by one, its link was already consumed, or the row is gone.
func periodicRowForJob(st *store.Store, j *Job) *store.PeriodicJob {
	if st == nil || j == nil || j.ID == 0 {
		return nil
	}
	raw, err := st.GetKV(periodicJobKey(j.ID))
	if err != nil || raw == "" {
		return nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return nil
	}
	p, err := st.GetPeriodicJobByID(id)
	if err != nil {
		return nil
	}
	return p
}

// autoDoneCandidate reports whether j is a job the pass may still mark done:
// fired by a row whose setting is on, with no PR on its record and no hold
// mark. The tick
// holds such a job's blocked notification back until the pass has answered.
func autoDoneCandidate(st *store.Store, j *Job) bool {
	if j == nil || len(j.PRs) > 0 || j.FrozenAt != 0 {
		return false
	}
	p := periodicRowForJob(st, j)
	return p != nil && p.AutoDone
}

// holdForAutoDone reports whether the tick keeps back the blocked
// notification of a job it has just confirmed blocked: only a candidate's,
// and never under --mirror, where the pass that would send it does not run.
func (d *daemonState) holdForAutoDone(j *Job, mirror bool) bool {
	return !mirror && autoDoneCandidate(ActiveStore(), j)
}

// autoDoneTrack keeps j's blocked-since clock. st is the tick's confirmed
// state; anything but a live blocked cell drops the entry, so the settle
// window always measures one unbroken stretch (the pass also skips an entry
// this tick did not reach, for a job the tick's loop bailed on).
//
// A job found already blocked with no notification on this process' record
// was blocked before a restart. If it is a candidate its notification may
// have been held back by the process that is gone, so it is held again
// here: a job the pass then leaves is still announced, at the cost of a
// second notification for one that had been told already.
func (d *daemonState) autoDoneTrack(j *Job, st string, live bool, now time.Time) {
	if j == nil || j.ID == 0 {
		return
	}
	if st != "blocked" || j.State != "blocked" || !live {
		delete(d.AutoDone, j.ID)
		return
	}
	w := d.AutoDone[j.ID]
	if w == nil {
		w = &autoDoneWatch{since: now}
		d.AutoDone[j.ID] = w
		if !d.AutoDoneHeld[j.ID] && d.Notified["blocked:"+j.Slug] == 0 && autoDoneCandidate(ActiveStore(), j) {
			d.AutoDoneHeld[j.ID] = true
		}
	}
	w.seen = now
}

// autoDoneVerdict is what the pass decided for one job on one tick.
type autoDoneVerdict int

const (
	autoDoneGo    autoDoneVerdict = iota // mark it done
	autoDoneWait                         // not now; ask again next tick
	autoDoneLeave                        // never; the job is the operator's
)

// autoDoneDecide is the guard ladder for a job whose settle window has
// passed and whose row has the setting on. reason says why the answer is not
// autoDoneGo. The cheap, persistent refusals come first and the transcript
// scan last, so the transcript is read only once everything else is clear.
// Every read that fails answers wait: a job is marked done on evidence, never
// on the lack of it.
func autoDoneDecide(j *Job, all []*core.Peer) (autoDoneVerdict, string) {
	if len(j.PRs) > 0 {
		return autoDoneLeave, "it has a PR"
	}
	if j.FrozenAt != 0 {
		return autoDoneLeave, "it is on hold"
	}
	st := ActiveStore()
	if st == nil {
		return autoDoneWait, "the store is not available"
	}
	questions, err := st.ListQuestions(j.ID)
	if err != nil {
		return autoDoneWait, "its question rows could not be read"
	}
	for _, q := range questions {
		if strings.TrimSpace(q.Answer) == "" {
			return autoDoneLeave, "it has an open question (" + q.QID + ")"
		}
	}
	threads, err := st.ListThreads(j.ID)
	if err != nil {
		return autoDoneWait, "its side threads could not be read"
	}
	for _, t := range threads {
		if t.Answering && t.ClosedAt == 0 {
			return autoDoneWait, "a side thread is answering a question"
		}
	}
	zeus := CellZeus(j, all)
	if zeus == nil {
		return autoDoneWait, "its lead is not running"
	}
	if zeus.Status == "question" {
		return autoDoneWait, "its pane shows a dialog"
	}
	if len(zeus.Tasks) > 0 {
		return autoDoneWait, "its lead has a background task running"
	}
	if hit := ReadLimitHit(j); hit.At != 0 && hit.HandledAt == 0 {
		return autoDoneWait, "it is stopped on a usage limit"
	}
	if reason := autoDoneHealth(j, all); reason != "" {
		return autoDoneWait, "its cell is unhealthy: " + reason
	}
	if j.Agent == "codex" {
		// a rollout is not a claude transcript: none of the reads below
		// apply, and without them a stop cannot be told from a question
		return autoDoneLeave, "it is a codex job"
	}
	transcript := autoDoneTranscript(j, all)
	if FindPendingQuestion(transcript) != nil || pendingPlanApproval(transcript) {
		return autoDoneLeave, "its lead asked a question"
	}
	prompts, ended, err := leadTranscriptShape(transcript)
	switch {
	case err != nil:
		return autoDoneWait, "its transcript could not be read"
	case prompts > 1:
		return autoDoneLeave, "it was prompted again after it started"
	case !ended:
		return autoDoneWait, "its lead has not finished a turn"
	}
	// last, since it shells out to git: what a teardown would throw away
	work, err := autoDoneWork(j)
	if err != nil {
		return autoDoneWait, "its worktree could not be checked: " + err.Error()
	}
	if work != "" {
		return autoDoneLeave, work
	}
	return autoDoneGo, ""
}

// leadTranscriptShape reads a claude transcript once and answers two
// questions about its main chain. prompts counts the prompts a person typed
// into the session: `user` records that are prose, leaving out tool results,
// meta and compaction records, and everything core.MachineTyped recognizes
// (a tag-wrapped record, a teammate's report, kraken's own nudges and
// notices). A job nobody has steered has exactly one, the prompt its cell
// was spawned with; an interrupt counts, since a person pressed it. ended is
// true when the last main-chain record of the turn is an assistant message
// that calls no tool, which is what a finished turn leaves behind: a tool
// call, a tool result or a prompt after it means the turn was still open.
// An assistant record Claude Code wrote itself (model "<synthetic>": a login
// or limit banner, an API error, a placeholder reply) is no answer from the agent, so a turn that
// stops on one is still open too, whatever the stall classifier makes of it.
// That holds after a finished turn as well (an API error written while the
// machine slept): the health check's nudge draws a real answer, which ends
// the turn again.
func leadTranscriptShape(path string) (prompts int, ended bool, err error) {
	if path == "" {
		return 0, false, errors.New("no transcript")
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, false, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)
	for {
		line, rerr := r.ReadBytes('\n')
		if len(line) > 0 {
			var rec struct {
				Type             string `json:"type"`
				IsSidechain      bool   `json:"isSidechain"`
				IsMeta           bool   `json:"isMeta"`
				IsCompactSummary bool   `json:"isCompactSummary"`
				Message          struct {
					Model   string          `json:"model"`
					Content json.RawMessage `json:"content"`
				} `json:"message"`
			}
			if json.Unmarshal(line, &rec) == nil && !rec.IsSidechain {
				switch rec.Type {
				case "assistant":
					ended = rec.Message.Model != "<synthetic>" && !hasBlock(rec.Message.Content, "tool_use")
				case "user":
					if hasBlock(rec.Message.Content, "tool_result") {
						ended = false
					} else if !rec.IsMeta && !rec.IsCompactSummary && isTypedPrompt(rec.Message.Content) {
						prompts++
						ended = false
					}
				}
			}
		}
		if rerr == io.EOF {
			return prompts, ended, nil
		}
		if rerr != nil {
			return 0, false, rerr
		}
	}
}

// hasBlock reports whether a record's content is a block list holding a
// block of that type.
func hasBlock(content json.RawMessage, kind string) bool {
	var blocks []struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(content, &blocks) != nil {
		return false
	}
	for _, b := range blocks {
		if b.Type == kind {
			return true
		}
	}
	return false
}

// isTypedPrompt reports whether a user record's content is prose a person
// typed: a string, or text blocks with no tool result among them, whose
// first text core.MachineTyped does not recognize.
func isTypedPrompt(content json.RawMessage) bool {
	var text string
	if json.Unmarshal(content, &text) != nil {
		var blocks []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(content, &blocks) != nil {
			return false
		}
		found := false
		for _, b := range blocks {
			if b.Type == "tool_result" {
				return false
			}
			if b.Type == "text" && !found {
				text, found = b.Text, true
			}
		}
		if !found {
			return false
		}
	}
	return strings.TrimSpace(text) != "" && !core.MachineTyped(text)
}

// autoDonePass marks done every job whose row asks for it and whose stop has
// stood for autoDoneSettle with nothing for the operator to act on. It runs
// last among the tick's per-cell passes, since DoneJob tears the cell down
// and the passes before it read this tick's snapshot of live cells.
//
// A job the pass does not mark done gets the blocked notification the tick
// held back for it, once. A final refusal consumes the job's link to its
// row, so the same job is not looked at again; a wait leaves the link and
// asks again next tick. A job whose row has the setting off is asked about
// again every tick too (one kv read and one row read), so switching the
// setting on reaches a job that is already sitting blocked.
func (d *daemonState) autoDonePass(jobs []*Job, all []*core.Peer, now time.Time) {
	st := ActiveStore()
	if st == nil {
		return
	}
	for _, j := range jobs {
		w := d.AutoDone[j.ID]
		if w == nil || w.settled || !w.seen.Equal(now) || now.Sub(w.since) < autoDoneSettle {
			continue
		}
		row := periodicRowForJob(st, j)
		if row == nil {
			// not a periodic job, or its row is gone
			w.settled = true
			d.autoDoneTell(j, now)
			continue
		}
		if !row.AutoDone {
			// the setting is off (it may have been switched off since the
			// tick held the notification back)
			d.autoDoneTell(j, now)
			continue
		}
		verdict, reason := autoDoneDecide(j, all)
		switch verdict {
		case autoDoneWait:
			if !w.waited {
				w.waited = true
				dlogEvent("info", "auto-done-wait", "%s: not marking done yet: %s", j.Slug, reason)
			}
			d.autoDoneTell(j, now)
		case autoDoneLeave:
			w.settled = true
			unlinkPeriodicJob(st, j)
			dlogEvent("info", "auto-done-skip", "%s: left blocked (periodic %s has auto-done on, but %s)", j.Slug, row.Name, reason)
			d.autoDoneTell(j, now)
		case autoDoneGo:
			w.settled = true
			if _, err := autoDoneDone(j, autoDoneOutcome); err != nil {
				dlogEvent("error", "auto-done-failed", "%s: auto-done failed: %v", j.Slug, err)
				autoDoneNotify("kraken ⚠ "+j.Slug, "could not be marked done by itself: "+err.Error())
				d.Notified["blocked:"+j.Slug] = now.Unix()
				delete(d.AutoDoneHeld, j.ID)
				continue
			}
			unlinkPeriodicJob(st, j) // DoneJob's own unlink, repeated for a store it could not reach
			delete(d.AutoDone, j.ID)
			dlogEvent("info", "auto-done", "%s: stopped with no PR; marked done (periodic %s has auto-done on)", j.Slug, row.Name)
		}
	}
}

// autoDoneTell sends the blocked notification the tick held back for j
// (AutoDoneHeld), unless one has already gone out for this blocked stretch.
// A job the tick held nothing back for was told at its block, or blocked
// under an earlier process, and is not told again.
func (d *daemonState) autoDoneTell(j *Job, now time.Time) {
	if !d.AutoDoneHeld[j.ID] {
		return
	}
	delete(d.AutoDoneHeld, j.ID)
	key := "blocked:" + j.Slug
	if d.Notified[key] != 0 {
		return
	}
	autoDoneBlocked(j)
	d.Notified[key] = now.Unix()
}

// unlinkPeriodicJob forgets which row fired j, after which the pass never
// considers it. Called when the pass leaves the job to the operator, from
// DoneJob for every outcome and from ReactivateJob.
func unlinkPeriodicJob(st *store.Store, j *Job) {
	if st == nil || j == nil || j.ID == 0 {
		return
	}
	if err := st.DeleteKV(periodicJobKey(j.ID)); err != nil {
		dlogErr("auto-done: unlinking %s from its row failed: %v", j.Slug, err)
	}
}
