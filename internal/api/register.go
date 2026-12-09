package api

import (
	"net/http"

	"kraken/internal/jobs"
)

// routeMux is the one method registerRoutes needs: *http.ServeMux in
// production, patternRecorder for RoutePatterns.
type routeMux interface {
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

// patternRecorder collects the patterns registerRoutes registers and serves
// nothing.
type patternRecorder struct{ patterns []string }

func (p *patternRecorder) HandleFunc(pattern string, _ func(http.ResponseWriter, *http.Request)) {
	p.patterns = append(p.patterns, pattern)
}

// RoutePatterns is every pattern Register registers, plus the two subtrees
// web.Serve registers beside them (/api/artifact/, /api/upload/) — the list
// the gate's policy table is held against.
func RoutePatterns() []string {
	var rec patternRecorder
	registerRoutes(&rec)
	return append(rec.patterns, "/api/artifact/", "/api/upload/")
}

// Register wires every JSON API route onto mux — the board, its move
// actions, the job editor, and the peers/health endpoints. Route strings are
// wire-pinned: the iOS app and web/app.js address them by these exact
// paths.
//
// It also points jobs.OnFleetChanged at the board cache, so a nodes pass that
// changed a sibling's card list shows on the next board read rather than up
// to a cache TTL later (jobs cannot import api, so api installs the callback
// into jobs).
func Register(mux *http.ServeMux) {
	jobs.SetOnFleetChanged(webBoardCache.invalidate)
	// an ask run ends after its request has answered, so its row's answering
	// flag reaches the board through this hook rather than the request's own
	// invalidate
	jobs.AskDoneHook = webBoardCache.invalidate
	registerRoutes(mux)
}

func registerRoutes(mux routeMux) {
	mux.HandleFunc("/api/health", healthHandler)
	// hands a browser on this Mac the owner key as a cookie (gate.go)
	mux.HandleFunc("/api/owner", ownerHandler)
	mux.HandleFunc("/api/peers", peersHandler(defaultPeerSource))
	mux.HandleFunc("/api/peers/read", peersReadHandler(defaultPeerSource))
	mux.HandleFunc("/api/peers/capture", peersCaptureHandler(defaultPeerSource))
	mux.HandleFunc("/api/peers/send", mirrorGated(peersSendHandler(defaultPeerSource)))
	mux.HandleFunc("/api/peers/spawn", mirrorGated(peersSpawnHandler))
	mux.HandleFunc("/api/peers/kill", mirrorGated(peersKillHandler(defaultPeerSource)))
	mux.HandleFunc("/api/peers/open", mirrorGated(peersOpenHandler(defaultPeerSource)))
	// A code ref clicked in an artifact (editor.go). Mirror-gated with the
	// peers open it is modelled on, and for the same reason: it drives a real
	// GUI app on this Mac regardless of which DB is wired. Its own
	// local-origin gate is a second, narrower refusal inside the handler.
	mux.HandleFunc("/api/editor/open", mirrorGated(editorOpenHandler))
	// The artifact viewer's Finder button (finder.go): editor/open's sibling,
	// gated the same two ways for the same reasons.
	mux.HandleFunc("/api/finder/reveal", mirrorGated(finderRevealHandler))
	mux.HandleFunc("/api/board", boardHandler)
	// the archived cards, off the board poll since contract v8 and fetched on
	// demand; a read, so not mirror-gated
	mux.HandleFunc("/api/archived", archivedHandler)
	mux.HandleFunc("/api/usage", usageHandler)
	mux.HandleFunc("/api/account/switch", accountSwitchHandler)
	mux.HandleFunc("/api/account/mode", accountModeHandler)
	mux.HandleFunc("/api/draft", draftHandler)
	// The submit: /api/queue is the URL a shipped iOS build already posts for
	// its draft→queued drag, so the path is kept (Q4) while the action behind
	// it is now "start this job's cell, now, synchronously". /api/dequeue and
	// /api/start are gone with the queued column they served — nothing can
	// reach a state that either one addressed.
	mux.HandleFunc("/api/queue", webAction("submit", webSubmit))
	mux.HandleFunc("/api/done", webAction("done", webDone))
	mux.HandleFunc("/api/question", webAction("question", webAnswerQuestion))
	mux.HandleFunc("/api/doc-question", webAction("doc-question", webAnswerDocQuestion))
	mux.HandleFunc("/api/feedback", feedbackHandler)
	// The dream loop's two feedback reads. Both are exact patterns, so
	// neither shadows "/api/feedback" (a ServeMux exact pattern and a
	// different exact pattern never collide) and neither is a subtree.
	mux.HandleFunc("/api/feedback/sweep", feedbackSweepHandler)
	mux.HandleFunc("/api/feedback/snapshot", feedbackSnapshotHandler)
	// The watchlist's two write surfaces, split by column ownership — carl's
	// verdict on /api/watchlist, the agent's observation edits on
	// /api/watchlist/item (see watchlist.go's header). Both POSTs gate
	// themselves inline so their GET stays reachable under --mirror.
	mux.HandleFunc("/api/watchlist", watchlistHandler)
	mux.HandleFunc("/api/watchlist/item", watchItemHandler)
	mux.HandleFunc("/api/dream", dreamHandler)
	// Problems an agent reports about the harness (problem.go); the POST gates
	// itself inline so the GET stays reachable under --mirror.
	mux.HandleFunc("/api/problem", problemHandler)
	// One read-only SQL statement against kraken.db (sql.go). Owner tier in
	// the gate; not mirror-gated, since it cannot write.
	mux.HandleFunc("/api/sql", sqlHandler)
	// The mental model (mm.go): carl's own record of what he has read,
	// decided and noted. Every one of these is an exact pattern, so none
	// shadows another and none is a subtree — the same property that lets
	// "/api/feedback" and "/api/feedback/sweep" coexist above.
	//
	// The two GETs are ungated: a read is a read, and a mirror board must be
	// able to SHOW the model it may not write. The seven writes are gated via
	// mirrorGated at registration rather than inline, which is available here
	// for the reason it is on /api/slack/ack: every one of
	// them is a POST-ONLY path, so there is no GET on the same path that a
	// route wrapper would take down with it — which is also why the list and
	// the snapshot were given paths of their own rather than a GET arm on
	// /api/mm/... alongside a write.
	mux.HandleFunc("/api/mm", mmListHandler)
	mux.HandleFunc("/api/mm/snapshot", mmSnapshotHandler)
	mux.HandleFunc("/api/mm/decision", mirrorGated(mmDecisionHandler))
	mux.HandleFunc("/api/mm/artifact", mirrorGated(mmArtifactHandler))
	mux.HandleFunc("/api/mm/element", mirrorGated(mmElementHandler))
	mux.HandleFunc("/api/mm/code", mirrorGated(mmCodeHandler))
	mux.HandleFunc("/api/mm/note", mirrorGated(mmNoteHandler))
	mux.HandleFunc("/api/mm/detail", mirrorGated(mmDetailHandler))
	mux.HandleFunc("/api/mm/remove", mirrorGated(mmRemoveHandler))
	// The mind layer (schema v33). Same posture: the three reads open, every
	// write POST-only and therefore gated at registration.
	mux.HandleFunc("/api/mm/show", mmShowHandler)
	mux.HandleFunc("/api/mm/source", mmSourceHandler)
	mux.HandleFunc("/api/mm/flags", mmFlagsHandler)
	// capture is the read mark's alias for shipped phones (mmrun.go)
	mux.HandleFunc("/api/mm/capture", mirrorGated(mmCaptureHandler))
	mux.HandleFunc("/api/mm/flag", mirrorGated(mmFlagHandler))
	mux.HandleFunc("/api/mm/flag/raise", mirrorGated(mmFlagRaiseHandler))
	mux.HandleFunc("/api/mm/flag/dismiss", mirrorGated(mmFlagDismissHandler))
	mux.HandleFunc("/api/mm/flag/resolve", mirrorGated(mmFlagResolveHandler))
	// The mind runs (schema v39, mmrun.go): read marks, the run record and
	// replay. Writes are POST-only and gated at registration; the three
	// reads are open. confirm survives as a no-op-on-live route for old
	// clients; the evidence read is open.
	mux.HandleFunc("/api/mm/mark", mirrorGated(mmMarkHandler))
	mux.HandleFunc("/api/mm/mark/remove", mirrorGated(mmMarkRemoveHandler))
	mux.HandleFunc("/api/mm/marks", mmMarksHandler)
	mux.HandleFunc("/api/mm/runs", mmRunsHandler)
	mux.HandleFunc("/api/mm/run", mmRunHandler)
	mux.HandleFunc("/api/mm/replay", mirrorGated(mmReplayHandler))
	mux.HandleFunc("/api/mm/confirm", mirrorGated(mmConfirmHandler))
	mux.HandleFunc("/api/mm/evidence", mmEvidenceHandler)
	// Mid-conversation recall (recall.go): the cell hook's POST. Gated like
	// every other agent-side write, because a firing records what it
	// delivered (the per-job notes record) — it reads like a query and is not
	// one.
	mux.HandleFunc("/api/recall", mirrorGated(recallHandler))
	mux.HandleFunc("/api/questions", questionsHandler)
	// The artifact library (library.go). The first two are exact patterns, so
	// neither shadows the other — the same property that lets "/api/feedback"
	// and "/api/feedback/sweep" coexist above. The third is a SUBTREE, the one
	// on this surface beside /api/artifact/ and /api/upload/ over in web: its
	// path carries the row id and a display filename rather than a query
	// string, so a saved copy downloads under a real name with a real
	// extension. Both POSTs gate themselves INLINE (never mirrorGated here) —
	// /api/library's GET must stay reachable under --mirror, and the remove
	// gates the same way so a caller reaching the handler directly still hits
	// the refusal.
	mux.HandleFunc("/api/library", libraryHandler)
	mux.HandleFunc("/api/library/remove", libraryRemoveHandler)
	mux.HandleFunc("/api/library/artifact/", libraryArtifactHandler)
	// Goals (goals.go). Two exact patterns, so neither shadows the other and
	// neither is a subtree — the same property that lets "/api/job/raw" and
	// "/api/job/load" coexist below. /api/goals gates its POST inline so the
	// GET stays reachable under --mirror (a read is a read, and the phone's
	// drawer plus `kraken goals get` are both reads); /api/job/goal is
	// POST-only and gates itself inline too, so a caller reaching the handler
	// directly still hits the refusal.
	mux.HandleFunc("/api/goals", goalsHandler)
	// The job→goal link is a one-field route for the reason /api/job/color
	// is (jobcolor.go): the form save's editableJob gate would put labelling
	// out of reach on exactly the live cells it is most useful on, and a full
	// form save from a client that
	// predates the field would clear it.
	mux.HandleFunc("/api/job/goal", jobGoalHandler)
	// A cell's stack links (jobstack.go): one-field route like load and goal,
	// GET open, POST gated inline so `kraken stack get` and the board's read
	// stay reachable under --mirror.
	mux.HandleFunc("/api/job/stack", jobStackHandler)
	mux.HandleFunc("/api/threads", threadsHandler)
	mux.HandleFunc("/api/thread/read", threadReadHandler)
	// Zeus' own conversation tail for the steer modal's transcript panel
	// (transcript.go). A read, so ungated.
	mux.HandleFunc("/api/job/transcript", jobTranscriptHandler)
	// The agent map (activity.go, jobmsg.go, mappos.go, mapdraw.go): the
	// lead's event tail for the steer modal's events panel (a read,
	// ungated); a cell's `kraken s` reporting a message to another cell's
	// zeus (POST-only, gated at registration); and the saved card positions
	// and drawings, whose GETs stay open and whose POSTs gate themselves
	// inside the handler.
	mux.HandleFunc("/api/job/events", jobEventsHandler)
	mux.HandleFunc("/api/job/message", mirrorGated(jobMessageHandler))
	mux.HandleFunc("/api/map/positions", mapPositionsHandler)
	mux.HandleFunc("/api/map/drawings", mapDrawingsHandler)
	mux.HandleFunc("/api/retry", webAction("retry", webRetry))
	mux.HandleFunc("/api/kill", webAction("kill", webKill))
	mux.HandleFunc("/api/steer", webAction("steer", webSteer))
	mux.HandleFunc("/api/archive", webAction("archive", webArchive))
	mux.HandleFunc("/api/unarchive", webAction("unarchive", webUnarchive))
	mux.HandleFunc("/api/delete", webAction("delete", webDelete))
	mux.HandleFunc("/api/reactivate", webAction("reactivate", webReactivate))
	mux.HandleFunc("/api/stop", webAction("stop", webStop))
	mux.HandleFunc("/api/interrupt", webAction("interrupt", webInterrupt))
	mux.HandleFunc("/api/reorder", webReorderHandler)
	mux.HandleFunc("/api/job/raw", webJobRaw)
	mux.HandleFunc("/api/job/create", webJobCreate)
	mux.HandleFunc("/api/job/save", webJobSave)
	mux.HandleFunc("/api/job/form", webJobForm)
	mux.HandleFunc("/api/job/saveform", webJobSaveForm)
	// Colour is its own one-field route rather than part of the form save:
	// it is cosmetic, so it is deliberately usable on a LIVE cell (see
	// webJobColor). Its own mirror gate lives inside the handler, beside the
	// PushJobColor call that is the only thing needing one.
	mux.HandleFunc("/api/job/color", webJobColor)
	// Load is a read: the estimate is the daemon's Jev judgment on the lead's
	// final message (internal/jobs/loadjudge.go), so the route serves GET and
	// answers 405 to anything else. It stays its own one-field route rather
	// than folding into the board payload because `kraken load get` reads it
	// per job, and it needs no mirror gate since it writes nothing.
	mux.HandleFunc("/api/job/load", jobLoadHandler)
	// The hold mark on a blocked job, a one-field route for the same
	// editableJob reason as /api/job/color (jobfreeze.go). POST only, with its
	// mirror gate inline.
	mux.HandleFunc("/api/job/freeze", webJobFreeze)
	// Rename is a one-field route for the same editableJob reason as colour,
	// load and freeze, plus one of its own: a slug is identity rather than a field, so it
	// is never written as a side effect of an editor save (jobrename.go). Its
	// mirror gate is inline rather than a mirrorGated wrapper here so a caller
	// reaching the handler directly still hits it.
	mux.HandleFunc("/api/job/rename", webJobRename)
	// The Slack intake bot (slack.go, jobdraft.go). Every one of these is an
	// exact pattern, so none shadows another and none is a subtree — the same
	// property that lets "/api/job/raw" and "/api/job/load" coexist above.
	// The three reads stay open under --mirror (a read is a read); the two
	// WRITES are gated via mirrorGated at registration rather than inline,
	// which is available here because both are POST-ONLY paths, so there is
	// no GET on the same path that a route wrapper would take down with them.
	//
	// /api/job/draft is iris' only write surface on a job, and its gate list
	// is the safety property of the whole feature rather than a validation
	// nicety — see jobdraft.go's header.
	mux.HandleFunc("/api/slack/inbox", slackInboxHandler)
	mux.HandleFunc("/api/slack/status", slackStatusHandler)
	mux.HandleFunc("/api/slack/ack", mirrorGated(slackAckHandler))
	// /api/cell/context is a cell claude's statusline report (`kraken
	// ctx-hook --slug`), feeding the daemon's auto-handoff pass. POSTed by a
	// HOOK running inside the cell's pane rather than by an agent deciding to
	// call it, and gated anyway because it WRITES.
	mux.HandleFunc("/api/cell/context", mirrorGated(cellContextHandler))
	mux.HandleFunc("/api/job/list", jobListHandler)
	mux.HandleFunc("/api/job/draft", mirrorGated(jobDraftHandler))
	mux.HandleFunc("/api/upload", uploadHandler)
	// The board's background image (background.go): GET serves it, POST
	// uploads/replaces it, DELETE removes it. Ungated because ITS write
	// touches nothing but the wired kraken.db — no tmux pane, no process, no
	// file on disk — which is a strictly weaker footprint than /api/upload
	// above, itself ungated while also materializing a real file under
	// ~/.kraken/uploads.
	mux.HandleFunc("/api/background", backgroundHandler)
	mux.HandleFunc("/api/logs/files", webLogFiles)
	mux.HandleFunc("/api/logs", webLogRead)
	mux.HandleFunc("/api/pr-attach", prAttachHandler)
	// The cell-side StopFailure hook's report (limithit.go). Ungated on
	// purpose, like its neighbour /api/pr-attach and unlike the mirror-gated
	// writes further up: a mirror must still RECORD that a cell hit a usage
	// limit — it is the rescue, not the observation, that a mirror must never
	// perform, and that gate lives in the daemon's own !mirror block.
	mux.HandleFunc("/api/limit-hit", limitHitHandler)
	mux.HandleFunc("/api/logevent", logEventHandler)
	// The update POST is mirror-gated for the same reason every tmux-driving
	// route is, only more so: a mirror board is read-only by policy, and
	// rebuilding + reinstalling + restarting the LIVE deployment's binary is
	// the most destructive action on this whole surface. Its status GET is a
	// read and stays open.
	mux.HandleFunc("/api/update", mirrorGated(updateHandler))
	mux.HandleFunc("/api/update/status", updateStatusHandler)
	// Ship-iOS is gated for the same reason: a mirror board is read-only by
	// policy, and this one spends ten minutes of the Mac's CPU and pushes a
	// build to carl's real App Store Connect account under a build number
	// that can never be reused. Its status GET is a read and stays open.
	mux.HandleFunc("/api/ship-ios", mirrorGated(shipIOSHandler))
	mux.HandleFunc("/api/ship-ios/status", shipIOSStatusHandler)
	// The header's sleep button (sleep.go): GET reads whether this Mac's
	// sleep is disabled, POST sets it. The POST gates itself inline so the
	// GET stays reachable under --mirror.
	mux.HandleFunc("/api/sleep", sleepHandler)
	// Periodic jobs (periodic.go): GET lists them with the dream pass's
	// row first, POST adds, pauses, resumes, runs or removes one. The POST
	// gates itself inline so the list stays readable under --mirror.
	mux.HandleFunc("/api/periodic", periodicHandler)
	// Visibility is a one-field route for colour's reasons (jobvisibility.go):
	// usable on a live cell, and never cleared by a form save from a client
	// that predates it. Not mirror-gated: it writes a row and types nothing.
	mux.HandleFunc("/api/job/visibility", webJobVisibility)
	// The node API (nodes.go): what a sibling kraken reads and does here. All
	// exact patterns. The reads stay open under --mirror; announce writes the
	// registry and action reaches real panes, so both are gated.
	mux.HandleFunc("/api/node", nodeSelfHandler)
	mux.HandleFunc("/api/node/jobs", nodeJobsHandler)
	mux.HandleFunc("/api/node/job", nodeJobHandler)
	mux.HandleFunc("/api/node/job/raw", nodeJobRawHandler)
	mux.HandleFunc("/api/node/read", nodeReadHandler)
	mux.HandleFunc("/api/node/artifact", nodeArtifactHandler)
	mux.HandleFunc("/api/node/transcript", nodeTranscriptHandler)
	mux.HandleFunc("/api/node/thread/read", nodeThreadReadHandler)
	mux.HandleFunc("/api/node/announce", mirrorGated(nodeAnnounceHandler))
	mux.HandleFunc("/api/node/action", mirrorGated(nodeActionHandler))
	// The registry read and the proxies through which a paired client or this
	// Mac reads a sibling's readonly and public cells (the six relayed GETs)
	// and drives its public ones (the action proxy). The action proxy is
	// mirror-gated: a mirror must drive nothing real, and the sibling cannot
	// tell a mirror's request from the live deployment's. The relayed GETs
	// are reads.
	mux.HandleFunc("/api/nodes", nodesHandler)
	mux.HandleFunc("/api/nodes/action", mirrorGated(nodesActionHandler))
	mux.HandleFunc("/api/nodes/job/raw", nodesJobRawHandler)
	mux.HandleFunc("/api/nodes/read", nodesReadHandler)
	mux.HandleFunc("/api/nodes/artifact", nodesArtifactHandler)
	mux.HandleFunc("/api/nodes/transcript", nodesTranscriptHandler)
	mux.HandleFunc("/api/nodes/thread/read", nodesThreadReadHandler)
	// Pairing (pair.go). The password write is mirror-gated: it revokes every
	// paired device of the deployment whose database a mirror might hold.
	mux.HandleFunc("/api/pair/password", mirrorGated(pairPasswordHandler))
	mux.HandleFunc("/api/pair/challenge", pairChallengeHandler)
	mux.HandleFunc("/api/pair", pairAttemptHandler)
	mux.HandleFunc("/api/pair/revoke", pairRevokeHandler)
	mux.HandleFunc("/api/pair/devices", pairDevicesHandler)
}
