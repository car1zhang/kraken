// One typed function per endpoint.
//
// Paths are wire-pinned: internal/api/register.go's own comment says the iOS
// app and this board address them by these exact strings. Nothing here may
// invent, rename, or version a path.
//
// Mutations are PESSIMISTIC, matching the vanilla board's post() exactly: the
// caller awaits, then invalidates and refetches on BOTH success and failure.
// There is no client-side retry and no backoff anywhere — this is localhost
// (or a tailnet hop), the server memoizes /api/board for 2s, and a failed
// call's text belongs in the tick-stat corner rather than in a retry loop.

import type {
  AgentEvent,
  BackgroundUploadResult,
  CaptureResult,
  MarkReadResult,
  WebMindReplay,
  WebMindRun,
  WebMMMark,
  JobTranscript,
  DraftResult,
  DreamReports,
  GoalsPage,
  JobForm,
  LibraryPage,
  LogPage,
  PeersRead,
  PeriodicAddFields,
  PeriodicList,
  PeriodicRunResult,
  RenameResult,
  ThreadOp,
  ThreadRead,
  UploadResult,
  WatchlistPage,
  WatchState,
  WatchVerdict,
  WebBoard,
  WebJob,
  WebUsage,
  NodeEnvelope,
  NodeRead,
  PairDevicesResponse,
  RawJob,
  WebNode,
} from "./types.ts";
import type { Visibility } from "../lib/fleet.ts";
// The mental model's wire types live in lib/mm.ts and not in api/types.ts,
// which is an inversion in this file's imports: the contract froze
// `MMItem` as a lib/mm.ts export because its two pure consumers there are
// leaves, and a second copy of the shape here would be a second thing to keep
// in step. Nothing in lib/mm.ts imports this module, so there is no cycle.
import type {
  MMCreated,
  MMFlagsPage,
  MMPage,
  MMQuery,
  MMSourceView,
} from "../lib/mm.ts";
import type { CaptureSource } from "../lib/mind.ts";
// The same inversion for the map's drawing ops: lib/agentmap/drawings.ts
// imports nothing from this module.
import type { DrawOps } from "../lib/agentmap/drawings.ts";

/**
 * Same origin in production (the bundle is served off the same mux as /api).
 * In dev, vite proxies /api to 127.0.0.1:7777, so this is still "".
 */
const BASE = "";

/** Thrown for any non-2xx; `message` is the server's own `{error}` string. */
export class ApiError extends Error {
  readonly status: number;
  constructor(status: number, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
  }
}

async function parseError(res: Response): Promise<never> {
  let msg = `${res.status} ${res.statusText}`;
  try {
    const body = (await res.json()) as { error?: string };
    if (body && typeof body.error === "string" && body.error) msg = body.error;
  } catch {
    // a non-JSON error body (a proxy, a panic) is not itself an error worth
    // surfacing over the status line we already have
  }
  throw new ApiError(res.status, msg);
}

export async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(BASE + path, { signal });
  if (!res.ok) return parseError(res);
  return (await res.json()) as T;
}

export async function postJSON<T = { ok: true }>(
  path: string,
  body: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const res = await fetch(BASE + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body ?? {}),
    signal,
  });
  if (!res.ok) return parseError(res);
  return (await res.json()) as T;
}

// ------------------------------------------------------------ reads

/**
 * The board poll, WITHOUT the archived cards (`?archived=0`): one card per job
 * ever archived was most of the payload, read every three seconds to draw a
 * drawer that is usually shut. `fetchArchived` gets them when they are needed;
 * the board still says how many there are (`archived_count`).
 */
export const fetchBoard = (signal?: AbortSignal) =>
  getJSON<WebBoard>("/api/board?archived=0", signal);

/** Every archived job's card (`GET /api/archived`), fetched on demand by useBoard. */
export const fetchArchived = (signal?: AbortSignal) =>
  getJSON<{ jobs: WebJob[] }>("/api/archived", signal);

export const fetchUsage = (signal?: AbortSignal) =>
  getJSON<WebUsage>("/api/usage", signal);

export const fetchDraft = (slug: string, signal?: AbortSignal) =>
  getJSON<DraftResult>(`/api/draft?slug=${encodeURIComponent(slug)}`, signal);

export const fetchJobForm = (slug: string, signal?: AbortSignal) =>
  getJSON<JobForm>(`/api/job/form?slug=${encodeURIComponent(slug)}`, signal);

export const fetchThreadRead = (
  slug: string,
  tid: string,
  n = 50,
  signal?: AbortSignal,
) =>
  getJSON<ThreadRead>(
    `/api/thread/read?slug=${encodeURIComponent(slug)}&tid=${encodeURIComponent(tid)}&n=${n}`,
    signal,
  );

export const capturePane = (pane: string, signal?: AbortSignal) =>
  getJSON<CaptureResult>(
    `/api/peers/capture?pane=${encodeURIComponent(pane)}`,
    signal,
  );

/** `file` is "events" or "events:<id>"; omit for the newest page. */
export const fetchLog = (file?: string, signal?: AbortSignal) =>
  getJSON<LogPage>(
    file ? `/api/logs?file=${encodeURIComponent(file)}` : "/api/logs",
    signal,
  );

/** Every night report, newest first. */
export const fetchDream = (signal?: AbortSignal) =>
  getJSON<DreamReports>("/api/dream", signal);

/**
 * The watchlist. An empty `state` means EVERY row — the filter is a
 * narrowing, not a required argument — but the DREAM view always asks for
 * "watching", since shipped and declined rows are finished business.
 */
export const fetchWatchlist = (
  state: WatchState = "watching",
  signal?: AbortSignal,
) =>
  getJSON<WatchlistPage>(
    state ? `/api/watchlist?state=${encodeURIComponent(state)}` : "/api/watchlist",
    signal,
  );

/**
 * Carl's verdict on one watchlist row — the ONLY inbound channel the dream
 * loop has, read first by the next run.
 *
 * The comment rides along with the verdict rather than saving separately:
 * one click, no second control. An empty verdict AND an empty comment is the
 * documented undo, clearing commented_at with them. Every agent-owned key is
 * absent by construction; the server refuses one by name if it appears.
 */
export const setWatchVerdict = (
  id: number,
  verdict: WatchVerdict | "",
  comment: string,
) => postJSON("/api/watchlist", { id, verdict, comment });

/**
 * The current week's and today's goals, standalone.
 *
 * The BOARD payload already carries the same two lists, and every surface that
 * has the board reads them from there — this exists for the one surface that
 * does not: the editor's goal picker, which is handed a single `WebJob` and no
 * payload, and needs the pickable list. With a `slug` the server also answers
 * `job_goals` (and `job_goal`, its head) for that job's links whatever their
 * period; the picker does not ask for it (it reads `job.goals`, the same fact
 * off the board), so the argument stays off this signature until something
 * needs it.
 */
export const fetchGoals = (signal?: AbortSignal) =>
  getJSON<GoalsPage>("/api/goals", signal);

/**
 * The saved-artifact library, newest first. Open under `--mirror` (it reads
 * frozen bytes and touches no job), unlike the two writes below.
 */
export const fetchLibrary = (signal?: AbortSignal) =>
  getJSON<LibraryPage>("/api/library", signal);

// ------------------------------------------------------------- peers
//
// One read and one write over the generic PEERS routes — `k r` and `k s`
// for any one claude in one tmux pane.

/**
 * The tail of one pane's transcript. `n` counts NON-tool blocks and the server
 * clamps it to 50, so asking for more re-reads a large transcript tail on every
 * tick for blocks nobody scrolled to — the same reason ThreadOverlay leaves the
 * thread read's `n` at the server default.
 */
export const fetchPaneRead = (pane: string, n = 30, signal?: AbortSignal) =>
  getJSON<PeersRead>(
    `/api/peers/read?pane=${encodeURIComponent(pane)}&n=${n}`,
    signal,
  );

/**
 * Type a message into a pane. This is `k s`: the server re-verifies the pane
 * still holds the expected agent before it sends, so a stale pane id from a
 * poll two ticks ago is refused rather than delivered to whatever took the
 * pane over.
 */
export const sendToPane = (pane: string, message: string) =>
  postJSON("/api/peers/send", { pane, message });

export const fetchUpdateStatus = (signal?: AbortSignal) =>
  getJSON<import("./types.ts").WebUpdate>("/api/update/status", signal);

export const fetchShipStatus = (signal?: AbortSignal) =>
  getJSON<import("./types.ts").WebShipIOS>("/api/ship-ios/status", signal);

// ------------------------------------------------- job state transitions
//
// Every one of these shares the {ok:true} / {error:string} convention, which
// is why contract_test.go covers them generically rather than one by one.

const slugAction = (path: string) => (slug: string) =>
  postJSON(path, { slug });

/**
 * SUBMIT. The URL is the old queue one and the name follows it, but the
 * request is no longer a parking write: the server cuts the worktree and
 * spawns the cell before it answers, so this call is measured in seconds and
 * refuses with a 409 whose body carries the reason. `/api/dequeue` and
 * `/api/start` are gone from the server — nothing here may post them.
 */
export const queueJob = slugAction("/api/queue");
export const doneJob = slugAction("/api/done");
export const stopJob = slugAction("/api/stop");
/** zeus alone — the steer modal's ■ interrupt; stopJob reaches every pane. */
export const interruptJob = slugAction("/api/interrupt");
export const retryJob = slugAction("/api/retry");
export const killJob = slugAction("/api/kill");
export const archiveJob = slugAction("/api/archive");
export const unarchiveJob = slugAction("/api/unarchive");
export const deleteJob = slugAction("/api/delete");

export const steerJob = (slug: string, text: string) =>
  postJSON("/api/steer", { slug, text });

/** `text` is empty for a plain done→blocked reactivate. */
export const reactivateJob = (slug: string, text = "") =>
  postJSON("/api/reactivate", { slug, text });

/** `text` is the 1-based option index as a string, per the wire contract. */
export const answerQuestion = (slug: string, optionIndex: number) =>
  postJSON("/api/question", { slug, text: String(optionIndex) });

export const answerDocQuestion = (slug: string, id: string, text: string) =>
  postJSON("/api/doc-question", { slug, id, text });

export const reorderColumn = (column: string, slugs: string[]) =>
  postJSON("/api/reorder", { column, slugs });

export const saveDraft = (slug: string, text: string) =>
  postJSON("/api/draft", { slug, text });

// ------------------------------------------------------------ feedback
//
// One endpoint, four request shapes. Kept as four named functions because a
// single union-typed one reads as "anything goes" at the call site.

export const createFeedback = (
  slug: string,
  home: string,
  name: string,
  feedback: string,
) => postJSON("/api/feedback", { slug, home, name, feedback });

export const editFeedback = (slug: string, id: number, feedback: string) =>
  postJSON("/api/feedback", { slug, id, feedback });

export const deleteFeedback = (slug: string, id: number) =>
  postJSON("/api/feedback", { slug, id, delete: true });

// ------------------------------------------------------------ library
//
// The same {slug, home, name} triple `createFeedback` sends, and for the same
// reason: it is what `artifactParts` recovers from the URL the viewer is
// showing, so the artifact addressed is exactly the one on screen. The server
// resolves it, freezes the CURRENT bytes and upserts by (job, name) — a re-save
// replaces the snapshot and keeps the row id, so this is idempotent rather than
// duplicating.

export const saveToLibrary = (slug: string, home: string, name: string) =>
  postJSON<{ ok: true; id: number }>("/api/library", { slug, home, name });

/** Drop one saved row by its id — the id the list served, never a slug. */
export const removeFromLibrary = (id: number) =>
  postJSON("/api/library/remove", { id });

// ------------------------------------------------- mental model
//
// One read and six of the family's seven writes; `/api/mm/code` is the Zed
// task's, posted by `k mm mark` and reachable from no board surface. Kept as
// one named function per route rather than a single union-typed `markMM`, for
// the feedback family's reason: a union-typed one reads as "anything goes" at
// the call site, and these differ in what they FREEZE — a whole artifact's
// bytes, one element's text, a question's answer — which is the part a reader
// of the call site needs to see.
//
// Every create is IDEMPOTENT server-side: an identical live mark answers
// `{id, already: true}` rather than a second row, so a double press costs a
// round trip and nothing else. Every toggle-off goes through `removeMM`,
// which INVALIDATES (reason `removed`) — nothing in the mental model is ever
// deleted, so a dropped mark stays readable in the memory pane.

/**
 * Every item, newest first, live and invalidated alike. `fetchLibrary`'s
 * shape exactly, and for the same reason: the one surface that filters
 * (the MENTAL MODEL pane) needs the invalidated rows to filter TO, and the
 * three that only test membership discard them in one predicate.
 */
export const fetchMM = (signal?: AbortSignal, query: MMQuery = {}) =>
  getJSON<MMPage>("/api/mm" + mmQueryString(query), signal);

/**
 * `?q=&repo=&dir=&scope=&live=` for `GET /api/mm`, with every empty field left
 * OUT rather than sent as `q=`: the server reads an empty param as "no filter"
 * anyway, and an unfiltered list keeps the exact bare url it always had.
 */
export const mmQueryString = (query: MMQuery): string => {
  const p = new URLSearchParams();
  for (const key of ["q", "repo", "dir", "scope"] as const) {
    const v = query[key]?.trim();
    if (v) p.set(key, v);
  }
  if (query.live) p.set("live", "1");
  const s = p.toString();
  return s ? "?" + s : "";
};

/** Raised (or, with another state, pending/dismissed) contradiction flags. */
export const fetchMMFlags = (state = "raised", signal?: AbortSignal) =>
  getJSON<MMFlagsPage>(
    "/api/mm/flags" + (state ? `?state=${encodeURIComponent(state)}` : ""),
    signal,
  );

/**
 * carl's verdict on a raised flag: `drop` invalidates the flagged item (reason
 * `contradicted`) and closes the flag, `keep` closes it alone.
 */
export const resolveMMFlag = (id: number, resolution: "drop" | "keep") =>
  postJSON<{ ok: true }>("/api/mm/flag/resolve", { id, resolution });

/** What an item was captured from, as the server can still show it. */
export const fetchMMSource = (id: number, signal?: AbortSignal) =>
  getJSON<MMSourceView>(`/api/mm/source?id=${id}`, signal);

/**
 * Record highlighted text as a READ MARK for a mind run: the job's next
 * mind run (its Done run, else the daily catch-all) reads it. No live cell is
 * needed and `slug` may be "" for text that belongs to no job. 404 when the
 * slug names no job; the caller shows the server's sentence.
 */
export async function markRead(
  slug: string,
  text: string,
  source: CaptureSource,
): Promise<MarkReadResult> {
  return postJSON<MarkReadResult>("/api/mm/mark", { slug, text, source });
}

/** Mind runs, newest first — the list only, never a blob. */
export const fetchMMRuns = (slug?: string, n?: number, signal?: AbortSignal) => {
  const p = new URLSearchParams();
  if (slug) p.set("slug", slug);
  if (n && n > 0) p.set("n", String(n));
  const s = p.toString();
  return getJSON<{ runs: WebMindRun[] }>("/api/mm/runs" + (s ? "?" + s : ""), signal);
};

/** One run whole, plus one of its blobs as text (the server's default when omitted). */
export const fetchMMRun = (
  id: number,
  blob?: "report" | "manifest" | "answer" | "bundle",
  signal?: AbortSignal,
) =>
  getJSON<{ run: WebMindRun; blob: string }>(
    `/api/mm/run?id=${id}` + (blob ? `&blob=${encodeURIComponent(blob)}` : ""),
    signal,
  );

/** Read marks, newest first; every job's when `slug` is empty. */
export const fetchMMMarks = (slug?: string, pending?: boolean, signal?: AbortSignal) => {
  const p = new URLSearchParams();
  if (slug) p.set("slug", slug);
  if (pending) p.set("pending", "1");
  const s = p.toString();
  return getJSON<{ marks: WebMMMark[] }>("/api/mm/marks" + (s ? "?" + s : ""), signal);
};

/** Delete one PENDING mark; 409 once a run has consumed it. */
export const removeMMMark = async (id: number): Promise<void> => {
  await postJSON("/api/mm/mark/remove", { id });
};

/**
 * Judge a recorded run's bundle again under the current mind skill. A dry run
 * (the default) writes nothing and answers the diff; `write` applies the new
 * answer as a fresh `replay` run. 409 when the bundle has been pruned.
 */
export const replayMMRun = (id: number, write = false) =>
  postJSON<WebMindReplay>("/api/mm/replay", { id, write });

/**
 * zeus' last `turns` transcript TURNS — each of carl's prompts and everything
 * zeus did after it — the steer modal's read-only panel. The server drops the
 * oldest whole turns past its block cap, never a turn's head.
 */
export const fetchJobTranscriptTurns = (slug: string, turns = 5, signal?: AbortSignal) =>
  getJSON<JobTranscript>(
    `/api/job/transcript?slug=${encodeURIComponent(slug)}&turns=${turns}`,
    signal,
  );

/**
 * The lead's newest `n` transcript events (GET /api/job/events) — the steer
 * modal's events panel. The server clamps `n` to 1..200 and always answers an
 * array, `[]` when there is nothing to read; the `?? []` is for a server
 * predating the route's body shape, not for a documented null.
 */
export async function fetchJobEvents(
  slug: string,
  n: number,
  signal?: AbortSignal,
): Promise<AgentEvent[]> {
  const res = await getJSON<{ events?: AgentEvent[] | null }>(
    `/api/job/events?slug=${encodeURIComponent(slug)}&n=${n}`,
    signal,
  );
  return res.events ?? [];
}

/**
 * Every saved agent-map card position (GET /api/map/positions), keyed by the
 * board's own card key (lib/jobKey.ts) — opaque to the server.
 */
export async function fetchMapPositions(
  signal?: AbortSignal,
): Promise<Record<string, [number, number]>> {
  const res = await getJSON<{ positions?: Record<string, [number, number]> | null }>(
    "/api/map/positions",
    signal,
  );
  return res.positions ?? {};
}

/**
 * Merge `changes` into the saved positions (POST /api/map/positions). The
 * server keeps every key not named here, so a client sends only the cards it
 * moved — never the whole set it believes is current.
 */
export async function saveMapPositions(
  changes: Record<string, [number, number]>,
): Promise<void> {
  await postJSON("/api/map/positions", { positions: changes });
}

/**
 * Every saved agent-map drawing (GET /api/map/drawings), by id, as the server
 * sent it: the caller puts it through lib/agentmap/drawings.ts'
 * sanitizeDrawings before showing any of it.
 */
export async function fetchMapDrawings(signal?: AbortSignal): Promise<Record<string, unknown>> {
  const res = await getJSON<{ drawings?: Record<string, unknown> | null } | null>("/api/map/drawings", signal);
  return res?.drawings ?? {};
}

/**
 * Apply drawing ops (POST /api/map/drawings): the server removes `remove`,
 * then sets `set`, and keeps every id the call does not name. Both keys are
 * always sent. `signal` lets the caller give up on a POST that does not
 * answer (the map aborts one after DRAW_SAVE_TIMEOUT_MS).
 */
export async function saveMapDrawings(ops: DrawOps, signal?: AbortSignal): Promise<void> {
  await postJSON("/api/map/drawings", { set: ops.set, remove: ops.remove }, signal);
}

/**
 * Freeze the whole artifact as read. The same {slug, home, name} triple
 * `createFeedback` and `saveToLibrary` send — what `artifactParts` recovers
 * from the URL the viewer is showing, so the artifact marked is exactly the
 * one on screen.
 */
export const markArtifactRead = (slug: string, home: string, name: string) =>
  postJSON<MMCreated>("/api/mm/artifact", { slug, home, name });

/** Freeze ONE passage of an artifact — a selection, or one table's text. */
export const markElementRead = (
  slug: string,
  home: string,
  name: string,
  text: string,
) => postJSON<MMCreated>("/api/mm/element", { slug, home, name, text });

/**
 * Mint an answered doc question as a DECISION. The server copies the
 * question's text, context, recommendation and answer out of the questions
 * table — the copy is what survives the job's hard delete, which the question
 * row does not.
 */
export const markDecision = (slug: string, qid: string) =>
  postJSON<MMCreated>("/api/mm/decision", { slug, qid });

/** Freeze what a cell said about itself — the steer modal's detail line. */
export const markDetail = (slug: string, text: string) =>
  postJSON<MMCreated>("/api/mm/detail", { slug, text });

/** A note carl writes himself; belongs to no job and no artifact. */
export const addMMNote = (text: string, context = "") =>
  postJSON<MMCreated>("/api/mm/note", { text, context });

/** Drop one mark by the id the list served. Invalidates; never deletes. */
export const removeMM = (id: number) => postJSON("/api/mm/remove", { id });

/**
 * Confirm a `proposed` item (a legacy row from before mind runs) so it goes
 * live. No board surface calls it any more; the route stays for old clients.
 */
export const confirmMM = (id: number) => postJSON<{ ok: true }>("/api/mm/confirm", { id });

// ------------------------------------------------------------ threads

/**
 * `model` is read by the BRANCH op alone — every other op ignores it, so a
 * rename or a send never restates (or accidentally rewrites) the thread's
 * model. It carries a THREAD_MODELS alias, and the server 400s anything else by
 * name, which is why the picker is the only thing that sets it.
 *
 * `headless` is read by BRANCH alone too: true (or absent, for an `ask` role)
 * asks for a headless ask thread, false for a pane thread. It is orthogonal to
 * `role`. A NEW mind thread cannot be branched at all since mind runs replaced
 * it (the server answers `role: "mind"` with a 409); existing mind threads are
 * read-only history, and were always panes. It rides the body only when the caller passes it,
 * since the spread copies only the keys `extra` holds.
 */
export const threadOp = (
  slug: string,
  op: ThreadOp,
  extra: {
    tid?: string;
    title?: string;
    text?: string;
    model?: string;
    /** branch only: `ask` (default) or `mind`. */
    role?: "ask" | "mind";
    /** branch only: headless (an ask thread, no pane) or a pane thread. */
    headless?: boolean;
  } = {},
) => postJSON<{ ok: true; tid?: string }>("/api/threads", { slug, op, ...extra });

// ------------------------------------------------------------ job editor

export const createJob = (slug: string) =>
  postJSON<JobForm>("/api/job/create", { slug });

/**
 * mtime 0 deliberately opts out of the optimistic lock: the editor autosaves
 * on a 600ms debounce and a conflict dialog mid-typing is worse than
 * last-writer-wins on a single-user board.
 */
export const saveJobForm = (form: Partial<JobForm> & { slug: string }) =>
  postJSON<{ ok: boolean; mtime: number; warn?: string }>(
    "/api/job/saveform",
    form,
  );

// ------------------------------------------------------------ host actions

export const openTmux = (target: { pane?: string; slug?: string }) =>
  postJSON<{ ok: boolean; note?: string; focus_error?: string }>(
    "/api/peers/open",
    target,
  );

/**
 * Raise a pane and reduce the response to the one line a note slot shows:
 * a raise that worked but could not focus the terminal still surfaces its
 * note, and a clean raise surfaces nothing. Throws are the caller's — the
 * server's own sentence belongs beside whichever button was pressed.
 */
export const raisePane = async (pane: string): Promise<string> => {
  const r = await openTmux({ pane });
  return r.focus_error || r.note || "";
};

/**
 * Open a code ref in the editor on THIS machine — the click end of
 * lib/codeRefs.ts.
 *
 * `slug` is what resolves the checkout: the server looks the job up, prefers
 * its live worktree, and falls back to the primary checkout with a `note` when
 * the worktree has been torn down. The path stays relative for exactly that
 * reason — the board cannot know which root it will land under.
 *
 * `archived` picks WHICH namespace that lookup runs in, and it is not optional
 * decoration. An archived job and a live one may carry the same slug (see
 * WebJob.archived — the board deliberately lists both), and the server resolves
 * a live job first, so an unflagged call from an archived job's artifact opens
 * the WRONG checkout without saying so. It is sent only when true because
 * `archived: false` and "not archived" are the same statement, and the wire
 * carries the shorter one.
 *
 * `line` and `col` are omitted from the body rather than sent as 0 when the ref
 * carries neither, because 0 and "no line given" are the same value on the wire
 * and the omission is the honest one.
 *
 * Deliberately NOT routed through the shared mutation path: this changes
 * nothing on the board, so there is nothing to invalidate, and its two
 * interesting outcomes (a note about a torn-down worktree, an ambiguous
 * basename) are messages for the reader rather than status-bar failures.
 */
export const openInEditor = (
  slug: string,
  path: string,
  line?: number,
  col?: number,
  archived?: boolean,
) =>
  postJSON<{ ok?: boolean; note?: string; error?: string }>(
    "/api/editor/open",
    {
      slug,
      path,
      ...(line === undefined ? {} : { line }),
      ...(col === undefined ? {} : { col }),
      ...(archived ? { archived: true } : {}),
    },
  );

/**
 * Reveal a LIVE cell's artifact in Finder on THIS machine — the artifact
 * viewer's Finder button. `name` is the artifact's name relative to the cell's
 * artifacts dir, decoded (not the url-escaped form the artifact url carries).
 *
 * Not routed through the shared mutation path, for openInEditor's reason: it
 * changes nothing on the board, and its refusals (a click from another
 * machine, a cell torn down since the page loaded) belong in the toast.
 */
export const revealInFinder = (slug: string, name: string) =>
  postJSON<{ ok?: boolean; error?: string }>("/api/finder/reveal", {
    slug,
    name,
  });

export const switchAccount = (slug: string) =>
  postJSON<{ from: string; to: string; mode: string }>("/api/account/switch", {
    slug,
  });

export const setRotationMode = (mode: "auto" | "manual") =>
  postJSON<{ mode: string }>("/api/account/mode", { mode });

/**
 * Set (or clear) a job's colour. `""` clears it.
 *
 * The colour is written to the job file's `color` field, and the daemon then
 * types the SAME colour into the cell's live tmux pane on a later pass
 * (internal/jobs/color.go) — so this one POST is why a board swatch and a
 * pane's prompt bar end up the same pixel colour. The server validates the
 * name against jobs.ValidColor and 400s an unknown one.
 */
export const setJobColor = (slug: string, color: string) =>
  postJSON("/api/job/color", { slug, color });

/**
 * Put a blocked job on hold (`frozen: true`) or take it off (`false`).
 *
 * The server refuses with a 409 when asked to freeze a job that is not
 * blocked; thawing a job that is not frozen is a 200. Neither direction
 * changes the job's state: a frozen job is still blocked, and it thaws by
 * itself the moment its cell starts working again.
 */
export const freezeJob = (slug: string, frozen: boolean) =>
  postJSON<{ ok: boolean; frozen_at: number }>("/api/job/freeze", { slug, frozen });

// ------------------------------------------------------------ fleet

/**
 * Set a LOCAL job's visibility — `private` (never leaves this machine),
 * `readonly` (the default), `public` (other krakens may drive it). A
 * one-field route like colour, usable on a live cell for the same reason.
 */
export async function setJobVisibility(slug: string, visibility: Visibility): Promise<void> {
  await postJSON("/api/job/visibility", { slug, visibility });
}

/** The registry, with each node's polled job list (`jobs`) filled. */
export function fetchNodes(signal?: AbortSignal): Promise<{ nodes: WebNode[] }> {
  return getJSON<{ nodes: WebNode[] }>("/api/nodes", signal);
}

/** This node's own envelope — the Devices overlay's identity row. */
export const fetchNodeSelf = (signal?: AbortSignal) =>
  getJSON<NodeEnvelope>("/api/node", signal);

/**
 * Drive a remote cell through this node's proxy. Most actions need a PUBLIC
 * card; the three thread actions (`thread-ask`, `thread-send`, `thread-kill`)
 * are admitted on readonly cards too. The owner node re-checks the job's
 * visibility at request time, so a card that went readonly between polls
 * refuses a public-only action with a 403 rather than acting. Resolves to
 * whatever the owner replied (`{ok:true}` for most actions, plus `tid` for
 * `thread-ask`).
 */
export function postNodeAction(
  node: string,
  slug: string,
  action: string,
  payload: Record<string, unknown> = {},
): Promise<unknown> {
  return postJSON<unknown>("/api/nodes/action", { node, slug, action, payload });
}

/** A remote readonly or public job's raw text, same body as `GET /api/job/raw`. */
export function fetchNodeJobRaw(node: string, slug: string, signal?: AbortSignal) {
  return getJSON<RawJob>(
    `/api/nodes/job/raw?node=${encodeURIComponent(node)}&slug=${encodeURIComponent(slug)}`,
    signal,
  );
}

/**
 * A remote readonly or public cell's last `n` zeus transcript blocks. Kept as
 * the `/api/nodes/read` client, but no SPA view calls it now — the remote
 * steer modal reads `fetchNodeTranscript` instead.
 */
export function fetchNodeRead(node: string, slug: string, n: number, signal?: AbortSignal) {
  return getJSON<NodeRead>(
    `/api/nodes/read?node=${encodeURIComponent(node)}&slug=${encodeURIComponent(slug)}&n=${n}`,
    signal,
  );
}

/**
 * A remote job's zeus transcript, proxied to its owner's `/api/job/transcript`
 * — the same body `fetchJobTranscriptTurns` reads locally.
 */
export function fetchNodeTranscript(
  node: string,
  slug: string,
  turns: number,
  signal?: AbortSignal,
): Promise<JobTranscript> {
  return getJSON<JobTranscript>(
    `/api/nodes/transcript?node=${encodeURIComponent(node)}&slug=${encodeURIComponent(slug)}&turns=${turns}`,
    signal,
  );
}

/**
 * One side thread of a remote job, proxied to its owner's `/api/thread/read`.
 * `n` rides only when given, so the owner's own default applies otherwise.
 */
export function fetchNodeThreadRead(
  node: string,
  slug: string,
  tid: string,
  n?: number,
  signal?: AbortSignal,
): Promise<ThreadRead> {
  return getJSON<ThreadRead>(
    `/api/nodes/thread/read?node=${encodeURIComponent(node)}&slug=${encodeURIComponent(slug)}&tid=${encodeURIComponent(tid)}` +
      (n !== undefined ? `&n=${n}` : ""),
    signal,
  );
}

// ------------------------------------------------------------ pairing

export function fetchPairDevices(signal?: AbortSignal): Promise<PairDevicesResponse> {
  return getJSON<PairDevicesResponse>("/api/pair/devices", signal);
}

/**
 * Set (non-empty) or clear (empty) the pairing password. Either revokes every
 * paired phone — `revoked` is how many. The 12-character floor is enforced
 * server-side too; the form's own check only saves a round trip.
 */
export function setPairPassword(password: string): Promise<{ ok: true; revoked: number }> {
  return postJSON<{ ok: true; revoked: number }>("/api/pair/password", { password });
}

export async function revokePairDevice(id: number): Promise<void> {
  await postJSON("/api/pair/revoke", { id });
}

// ------------------------------------------------------------ goals

/**
 * Every goal WRITE — add, update, remove — through one route and one function.
 *
 * `unknown` rather than a union of the three op shapes, deliberately: the
 * server is the validator (it 400s with a sentence the status corner shows
 * verbatim), and a hand-written union here would be a second, weaker copy of
 * that validation which drifts the moment an op grows a field. The call sites
 * in GoalsPanel spell each op out as an object literal, which is where the
 * shapes are readable.
 *
 * Bodies: `{op:"add", goal:{scope, period?, text, parent_id?}}` — an absent
 * period means the CURRENT one for that scope; `{op:"update", id, text?,
 * done?, parent_id?}` — an absent field is unchanged and an explicit
 * `parent_id: 0` clears it; `{op:"remove", id}`.
 *
 * Goes through the board `mutate` ritual at every call site: a goal write
 * moves the board payload's `goals` key, so the panel's next truth is the
 * refetch rather than local state.
 */
export const postGoals = (body: unknown) => postJSON("/api/goals", body);

/**
 * Add or remove ONE of a job's goal links, or clear them all with `goalId` 0.
 *
 * A job links many goals, so the write is per-link rather than a full replace:
 * `op` says which end of that link moves, and a client holding a stale list
 * can therefore never wipe a link some other surface just made — the property
 * a "here is the whole set" write loses. `op` is sent exactly when given, so
 * the clear-all keeps the one-field shape it has always had ({slug, goal_id:
 * 0}); every caller passing a goalId above 0 passes an op with it, and the
 * server refuses that pair without one.
 *
 * Its own one-field route rather than a field on the job form, for the colour
 * route's exact reason: `saveform` refuses a job whose cell is live — which is
 * when carl is most likely to be filing a running job under a goal — and a
 * full-replace save from a form that predates the field would wipe the link by
 * omitting it. The server also leaves the job's `rev` and `updated_at` alone,
 * so filing a job under a goal is not an edit to the job.
 */
export const postJobGoal = (slug: string, goalId: number, op?: "add" | "remove") =>
  postJSON("/api/job/goal", { slug, goal_id: goalId, ...(op ? { op } : {}) });

/**
 * Rename a job. `slug` is its CURRENT name and `to` is the free text carl
 * typed — the server slugifies it and answers with the name it actually
 * stored, which is what every caller re-points to.
 *
 * Deliberately NOT routed through the shared mutation path, for `createJob`'s
 * reason: a refusal here is the whole message (taken, reserved prefix, an
 * archived job's name, another job's former name) and it belongs beside the
 * input that caused it, where `mutate` would funnel it into the clock corner
 * and hand the caller a bare null.
 */
export const renameJob = (slug: string, to: string) =>
  postJSON<RenameResult>("/api/job/rename", { slug, to });

// ------------------------------------------------- update / ship
//
// These two deliberately do NOT go through the shared mutation path: their
// refusals are paragraphs (a ship in flight, a dirty tree, a wrong branch),
// and the shared path funnels failure text into the clock corner where a
// paragraph does not fit. Callers render these errors in the banner instead.

export const requestUpdate = (opts: { force?: boolean; test?: boolean } = {}) =>
  postJSON<{ ok: boolean; phase: string; from_sha?: string }>(
    "/api/update",
    opts,
  );

export const requestShipIOS = () =>
  postJSON<{ ok: boolean; phase: string }>("/api/ship-ios", {});

// ------------------------------------------------------------ sleep
//
// The header's sleep button. The POST names the state it wants and is
// answered with the state the Mac reports afterwards. Off the shared mutation
// path like the two above, and for a related reason: its one likely refusal
// (sudo has no passwordless rule for pmset) is a sentence with a fix in it,
// which belongs in a toast and not in the clock corner.

export const fetchSleep = (signal?: AbortSignal) =>
  getJSON<import("./types.ts").WebSleep>("/api/sleep", signal);

export const setSleepDisabled = (disabled: boolean) =>
  postJSON<import("./types.ts").WebSleep>("/api/sleep", { disabled });

// ------------------------------------------------------------ periodic jobs
//
// The PERIODIC view's one route. Every op is a POST of one JSON object to the
// same path, and postJSON's parseError already turns a refusal into an
// ApiError carrying the server's `error` text, which the view toasts.

export const fetchPeriodic = (signal?: AbortSignal) =>
  getJSON<PeriodicList>("/api/periodic", signal);

export const addPeriodic = (fields: PeriodicAddFields): Promise<unknown> =>
  postJSON<unknown>("/api/periodic", { op: "add", ...fields });

export const periodicOp = (
  op: "pause" | "resume" | "remove" | "auto-done-on" | "auto-done-off",
  name: string,
): Promise<unknown> => postJSON<unknown>("/api/periodic", { op, name });

export const runPeriodic = (name: string) =>
  postJSON<PeriodicRunResult>("/api/periodic", { op: "run", name });

// ------------------------------------------------------------ uploads

export async function uploadImage(
  slug: string,
  file: File,
): Promise<UploadResult> {
  const fd = new FormData();
  fd.append("slug", slug);
  fd.append("file", file);
  const res = await fetch(BASE + "/api/upload", { method: "POST", body: fd });
  if (!res.ok) return parseError(res);
  return (await res.json()) as UploadResult;
}

// -------------------------------------------------- board background
//
// The board's one optional background image (api/background.go): POST
// uploads/replaces it, DELETE removes it, and the board payload's
// `background.updated_at` stamp is both the "is one set" signal and the
// image URL's cache-buster.

export async function uploadBackground(
  file: File,
): Promise<BackgroundUploadResult> {
  const fd = new FormData();
  fd.append("file", file);
  const res = await fetch(BASE + "/api/background", {
    method: "POST",
    body: fd,
  });
  if (!res.ok) return parseError(res);
  return (await res.json()) as BackgroundUploadResult;
}

export async function removeBackground(): Promise<{ ok: true }> {
  const res = await fetch(BASE + "/api/background", { method: "DELETE" });
  if (!res.ok) return parseError(res);
  return (await res.json()) as { ok: true };
}

/**
 * The image URL for a set background. The ?v= stamp is what makes the
 * browser re-fetch exactly when the image changes: GET /api/background
 * serves a year-long Cache-Control on the strength of it.
 */
export const backgroundURL = (updatedAt: number) =>
  `${BASE}/api/background?v=${updatedAt}`;
