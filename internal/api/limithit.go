package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"kraken/internal/core"
	"kraken/internal/jobs"
	"kraken/internal/util"
)

// limithit.go — POST /api/limit-hit: the localhost mutation endpoint a
// StopFailure hook (`kraken limit-hook`, jobs/limithook.go) posts to when a
// claude dies on a usage limit — a cell's, naming its job by `slug`, or a
// STANDING agent's, naming itself by `agent` (iris is the one id on the
// accepted list; it has no hook of its own today and is rescued by the
// transcript arm, so this arm is reached only by a hand-run
// `kraken limit-hook --agent`). It sits beside /api/pr-attach for the same reason that one exists:
// the hook runs as its own short-lived process and kraken serve is the sole
// DB writer, so the hook reports and the server records.
//
// Deliberately NOT mirror-gated. A mirror board is read-only about jobs, but
// this route writes no job state — it records that a limit was observed, and
// the cross-slice rule is that a mirror must still RECORD hits while never
// rescuing. The rescue itself lives inside the daemon's `if !mirror` block,
// which is where that policy belongs: gating the record too would leave a
// mirror unable to say what it saw.

// limitHitReq is the request body — the values jobs.parseLimitPayload pulls
// out of one StopFailure payload, plus the one field that says WHO is
// reporting.
//
// Slug and Agent are that field, and exactly one of them is set: a cell's
// hook names its job's slug, a standing agent's hook names its fixed agent
// id (any id on the closed list — today just iris — is accepted). They are
// separate keys rather than one tagged identifier because
// the two resolve through entirely different machinery — a slug is looked up
// as a job and keyed on that job's immutable id, an agent id is checked
// against a closed list — and a single field would make an unknown value
// ambiguous exactly where the route has to refuse it.
type limitHitReq struct {
	Slug      string `json:"slug"`
	Agent     string `json:"agent"`
	Error     string `json:"error"`
	Details   string `json:"details"`
	SessionID string `json:"session_id"`
	AgentID   string `json:"agent_id"`
}

// limitHitDetailsMax caps the stored message. It is free text kraken did not
// author, shown as one line, so an over-long one is TRUNCATED rather than
// refused: the error TYPE is the payload this whole feature routes on, and
// losing a hit over a verbose message would mean a cell sitting exhausted
// with nothing recorded — the same call slackDispositionMax makes for the
// same reason.
const limitHitDetailsMax = 200

func limitHitHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		webJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req limitHitReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		webJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	// The reporter names itself exactly once. Neither field set is the old
	// "slug is required" case widened; BOTH set is refused rather than given a
	// precedence rule, because the two record under different keys and a body
	// carrying both is a client that does not know which owner it is reporting
	// for — picking one for it would file a cell's limit against iris, or the
	// reverse, and nothing would ever say so.
	if (req.Slug == "") == (req.Agent == "") {
		webJSON(w, http.StatusBadRequest, map[string]string{"error": "exactly one of slug or agent is required"})
		return
	}
	if req.Error == "" {
		webJSON(w, http.StatusBadRequest, map[string]string{"error": "error is required"})
		return
	}
	if req.Agent != "" {
		// A standing agent (iris) has no job, so there is nothing to
		// resolve: the id itself is the owner, checked against the closed list
		// jobs owns. An id outside it is a 400 naming the id and the accepted
		// ids (read from jobs.StandingAgentIDs, the list the check uses) — this
		// route is reachable from any localhost POST, and an unchecked id would
		// let one write an unbounded number of limit_hit rows nothing ever reads.
		if !jobs.IsStandingAgentID(req.Agent) {
			webJSON(w, http.StatusBadRequest, map[string]string{"error": fmt.Sprintf(
				"unknown standing agent %s (accepted: %s)", req.Agent, strings.Join(jobs.StandingAgentIDs(), ", "))})
			return
		}
		hit, err := jobs.RecordStandingLimitHit(req.Agent, req.Error,
			core.TruncateOneLine(req.Details, limitHitDetailsMax),
			req.SessionID, req.AgentID, time.Now())
		if err != nil {
			webJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		util.LogEvent("web", "info", "limit-hit",
			fmt.Sprintf("limit hit %s: %s (delivery %d)", req.Agent, req.Error, hit.Deliveries))
		webJSON(w, http.StatusOK, map[string]any{"ok": true, "deliveries": hit.Deliveries})
		return
	}
	// A slug matching no job is a 400 rather than a 404: the only client is a
	// hook kraken itself installed with the job's own slug baked into the
	// command string, so an unknown slug here means the request is malformed
	// (a stale hook from a torn-down job, a hand-typed POST), not that the
	// caller asked about a resource it merely doesn't have yet.
	// webJobFor, not JobBySlug: the slug the StopFailure hook posts was baked
	// into this cell's settings.json at spawn (jobs/cell.go's limitHookCommand)
	// and is never rewritten mid-run, so a renamed job would refuse its own
	// hook for the rest of that cell's life — and losing this arm costs the
	// rescue its FAST trigger, leaving only the transcript arm, whose lag
	// .claude/rules/kraken/accounts-and-limit-rescue.md measures in hours of a dead cell. The current slug is tried
	// first, so a live job named X always beats a renamed job that used to be X.
	j, _, ferr := webJobFor(req.Slug)
	if ferr != nil {
		webJSON(w, http.StatusBadRequest, map[string]string{"error": "no such job"})
		return
	}
	// the resolved *Job, not req.Slug: the record is keyed on the job's
	// immutable id, since archiving frees a slug and this row outlives the
	// job that wrote it (jobs/limithook.go's limitHitKey)
	// A mirror records the hit exactly as the live serve does and never
	// notifies: the thread arm is the one record path that can reach a
	// desktop notification, and "a mirror records, never acts" is drawn
	// here because this route is deliberately not mirror-gated.
	record := jobs.RecordLimitHit
	if mirrorModeOn() {
		record = jobs.RecordLimitHitMirror
	}
	hit, err := record(j, req.Error,
		// core.TruncateOneLine both one-lines (control characters, newlines
		// included, become spaces) and caps at 200 RUNES, so a multi-byte
		// message can't blow a byte-counted cap.
		core.TruncateOneLine(req.Details, limitHitDetailsMax),
		req.SessionID, req.AgentID, time.Now())
	if err != nil {
		webJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// Every accepted delivery logs, including error types the rescue will
	// never act on, and the type is written VERBATIM: this log is the only
	// place a change to Claude Code's error enum shows up before the rescue
	// silently stops firing. `details` is deliberately absent from the line —
	// it is text kraken did not author, and an error message is exactly where
	// a credential ends up quoted.
	// A side thread's hit says so in the line: it was recorded under the
	// thread's key, resolved, and the cell's rescue will never act on it, so
	// a reader correlating this log with a rescue event has to be told the
	// rescue is not coming.
	if hit.Thread != "" {
		util.LogEvent("web", "info", "limit-hit",
			fmt.Sprintf("limit hit %s: %s (side thread %s — the cell is untouched)", j.Slug, req.Error, hit.Thread))
	} else {
		util.LogEvent("web", "info", "limit-hit",
			fmt.Sprintf("limit hit %s: %s (delivery %d)", j.Slug, req.Error, hit.Deliveries))
	}
	webJSON(w, http.StatusOK, map[string]any{"ok": true, "deliveries": hit.Deliveries})
}
