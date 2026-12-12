package jobs

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"syscall"

	"kraken/internal/core"
)

// submit.go — SubmitJob, the ONE start surface.
//
// There used to be three: the board's queue action flipped a `ready` flag and
// left the daemon's queue pass to notice it a tick later, the board's start
// action started a queued job by hand, and the viewer's `s` key did the same
// from the TUI. Each carried its own copy of the validation, and they did not
// agree — the queue action refused an empty spec, the other two did not, so a
// job with no spec could start a cell with an empty prompt from two of the
// three doors. Submitting IS starting now, so the validation has exactly one
// home and every caller (POST /api/queue, the viewer's `s`, the dream tick
// creator) goes through it.
//
// SubmitJob writes NO job state of its own. StartCell owns the `working`
// write, and it makes it only once the cell is actually up — so a refusal
// here, and a StartCell that fails partway, both leave the job exactly as
// draft as it was before the request.

// submitStartCell is the start seam. It exists so a package test can assert
// SubmitJob's validation order and its "starts exactly once" contract without
// a git worktree, a tmux server, or the account binder's keychain — swap it,
// call SubmitJob, restore it. Nothing else in the binary may reassign it: the
// production value is StartCell and there is no second real start path.
var submitStartCell = StartCell

// submitLocks serializes SubmitJob per job id. The refusal ladder below is
// check-then-act with a seconds-wide gap: validation reads the job as a
// startable draft, StartCell's own already-live guard only turns true once
// `tmux new-session` has run, and the job's stored state flips later still,
// at StartCell's closing WriteJobState — so two near-simultaneous submits of
// one job (a client double-fire, two clients of one serve, a double tap)
// both passed every check and raced inside StartCell's `git worktree add`,
// where the loser died inside that command (the exact git text varies with
// arrival offset — `cannot lock ref` is the one instance measured) and
// answered first with a 409 that read as the start failing while the
// winner's cell came up. Under the lock the loser instead waits, then hits
// StartCell's already-live refusal — an honest answer. It is StartCell's
// refusal rather than the ladder's own already-started one because each
// request parses its own *Job: the loser's copy still says draft when it
// wakes. The ladder sits inside the lock simply because it is microseconds
// of reads on the caller's own copy — moving it out would buy nothing, and a
// future rung that reads shared state is covered by construction. The lock
// is per-PROCESS: the viewer's `s` calls SubmitJob from the `k v` process,
// outside this map, where only StartCell's live-session check covers it — a
// viewer-vs-board race on one job within the winner's start window remains
// open, accepted as a two-hands rarity. Keyed by the
// job's immutable id, not slug, so one job's multi-second start never delays
// a different job's; ids without a store row share key 0, which is harmless
// because StartCell's checkCellIdentity refuses those before any side
// effect. Entries are never removed: a *sync.Mutex per job ever submitted is
// a few dozen bytes in a process that restarts routinely.
var submitLocks sync.Map // job id (int64) → *sync.Mutex

func submitLock(id int64) *sync.Mutex {
	mu, _ := submitLocks.LoadOrStore(id, &sync.Mutex{})
	return mu.(*sync.Mutex)
}

// SubmitJob validates a job and starts its cell, synchronously. A nil return
// means the cell is up and the job reads `working`; any error means nothing
// was started and the job is untouched.
//
// The refusals run in a fixed order, cheapest-and-most-fundamental first, so
// the reason a caller is shown is the one that would still be true after
// fixing every later one:
//
//  1. unparseable — the file's own text is broken, so nothing else it says
//     (state, repo, spec) can be trusted.
//  2. done — a finished job is the record of what shipped; restarting it is
//     reactivate's job, not submit's.
//  3. already started — working or blocked. The cell exists (or existed);
//     kill returns it to draft if carl really wants a fresh one.
//  4. empty spec — the one refusal the old auto-start path never made, which
//     is exactly how a cell could come up with an empty prompt.
//
// Only then does it resolve the repo, then check that the branch prefix
// (KRAKEN_BRANCH_PREFIX) makes a valid git branch name (branchPrefixErr),
// then that the volume the cells live on has room for one more (diskPreflight),
// then — for a codex job — the codex launcher (codexPreflight), and only
// then does it start. All four checks are deliberately inside the refusal
// sequence rather than folded into StartCell: a bad `repo:` is a job-file
// mistake with a fixable message, and a bad branch prefix, a full disk or a
// missing or stale codex is a machine mistake with one, and discovering any
// of them before any worktree/tmux/rotation work happens is what makes it a
// clean refusal rather than a half-built cell.
func SubmitJob(j *Job) error {
	mu := submitLock(j.ID)
	mu.Lock()
	defer mu.Unlock()
	if j.Err != "" {
		return fmt.Errorf("%s is unparseable (%s) — fix the file first", j.Slug, j.Err)
	}
	if j.State == "done" {
		return fmt.Errorf("%s is done — reactivate it instead of submitting it again", j.Slug)
	}
	if j.Started() {
		return fmt.Errorf("%s has already started (%s) — kill it first if you want a fresh cell", j.Slug, j.State)
	}
	if jobPrompt(j) == "" {
		return fmt.Errorf("%s has an empty spec — write one before submitting", j.Slug)
	}
	repo, err := ResolveRepo(j.Repo)
	if err != nil {
		return fmt.Errorf("job %s: %v", j.Slug, err)
	}
	if err := branchPrefixErr(); err != nil {
		return fmt.Errorf("job %s: %v", j.Slug, err)
	}
	if err := diskPreflight(); err != nil {
		return fmt.Errorf("job %s: %v", j.Slug, err)
	}
	if err := codexPreflight(j); err != nil {
		return fmt.Errorf("job %s: %v", j.Slug, err)
	}
	return submitStartCell(j, repo)
}

// cellMinFreeBytes is the free space a submit needs on the volume holding the
// cells before it may start one more. A cell is a full worktree plus whatever
// its crew installs and builds in it, and a volume that fills takes every
// running cell down at once: the agent's shell cannot open its output file,
// test runs die at setup, and a turn's last records are never written, so a
// cell stops with no closing message. Refusing the start is the one point
// where that is still a sentence on a draft instead of a board of dead cells.
const cellMinFreeBytes uint64 = 5 << 30

// cellFreeBytes reports the bytes an unprivileged process may still write on
// the volume holding dir. A package var so a test can stand in for the volume.
var cellFreeBytes = func(dir string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, err
	}
	return uint64(st.Bavail) * uint64(st.Bsize), nil
}

// diskPreflight refuses a submit when the volume holding the cells has less
// than cellMinFreeBytes free. It asks about the nearest existing ancestor of
// the cells root, since a fresh install has not created that directory yet.
// A probe that cannot answer never refuses: the check exists to stop a start
// on a volume known to be full, and an unreadable volume is not that.
func diskPreflight() error {
	dir := cellsRoot()
	for {
		if _, err := os.Stat(dir); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil
		}
		dir = parent
	}
	free, err := cellFreeBytes(dir)
	if err != nil {
		return nil
	}
	if free < cellMinFreeBytes {
		return fmt.Errorf("only %.1f GB free on the volume holding %s, and a new cell needs %d GB — free some space, then submit again", float64(free)/(1<<30), cellsRoot(), cellMinFreeBytes>>30)
	}
	return nil
}

// codexPreflight is the ladder's last rung, for codex jobs only: the launcher
// the cell would spawn on must resolve (core.ResolveCodex — at or above the
// version floor) BEFORE any cell dir, worktree or tmux work exists, so a
// stale codex is a refusal here rather than a cell that comes up and dies
// (ResolveCodex's doc has the incident). A claude job never probes codex,
// whatever KRAKEN_CODEX says: the probe execs a binary, and a claude submit
// must not depend on one it will never run.
func codexPreflight(j *Job) error {
	if j.Agent != "codex" {
		return nil
	}
	_, err := core.ResolveCodex()
	return err
}
