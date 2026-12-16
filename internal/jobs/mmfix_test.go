package jobs

// Regression pins for the defects the PR 2 review rounds found after the blind
// suites were authored (50-contract.md amendments 7, 9, 11, 12 and 13).
// Written by the lead, sighted; each pins the obligation, not the
// implementation line.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kraken/internal/store"
)

// (Amendments 7 and 11 pinned ReviseMMItem and the mind thread's brief, both
// retired in job 674.)

// Amendment 9: `index`, `root` and `universal` are reserved by the files
// written beside the per-dir ones, so those dir slugs take a `-dir` suffix.
func TestMMDirFileNameReservesIndexRootAndUniversal(t *testing.T) {
	for dir, want := range map[string]string{
		"index":          "index-dir.md",
		"root":           "root-dir.md",
		"universal":      "universal-dir.md",
		"internal/jobs":  "internal-jobs.md",
		"index/sub":      "index-sub.md",
		"docs":           "docs.md",
		"internal/index": "internal-index.md",
	} {
		if got := mmDirFileName(dir); got != want {
			t.Errorf("mmDirFileName(%q) = %q, want %q", dir, got, want)
		}
	}
}

// A universal item reaches a cell worktree and nowhere the operator's own
// sessions load from: not the primary checkout, not ~/.claude/rules.
func TestMMUniversalItemsRenderOnlyIntoCellWorktrees(t *testing.T) {
	st := contractMLStore(t)
	primary, wt := edgeMLGitRepo(t, "unirepo", nil)
	id, err := st.AddMMItem(store.MMItem{Kind: "note", Source: "capture", Title: "a rule for every repo",
		Content: "c", Scope: "universal", CreatedAt: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := renderMMIntoWorktree(st, primary, wt); err != nil {
		t.Fatalf("renderMMIntoWorktree: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(wt, mmUniversalFile))
	if err != nil || !strings.Contains(string(b), "a rule for every repo") {
		t.Errorf("the cell worktree lacks the universal item: %v\n%s", err, b)
	}
	if out := edgeMLGit(t, wt, "status", "--porcelain"); strings.TrimSpace(out) != "" {
		t.Errorf("git status in the worktree is not clean:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(primary, mmRulesDir)); !os.IsNotExist(err) {
		t.Errorf("the primary checkout got a rules dir from a universal item alone (stat err %v)", err)
	}
	if _, err := os.Stat(mmGlobalPath()); !os.IsNotExist(err) {
		t.Errorf("%s was written (stat err %v)", mmGlobalPath(), err)
	}
	if err := st.InvalidateMMItem(id, 2, "removed", "by hand"); err != nil {
		t.Fatal(err)
	}
	if err := renderMMIntoWorktree(st, primary, wt); err != nil {
		t.Fatalf("renderMMIntoWorktree after the item went: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wt, mmUniversalFile)); !os.IsNotExist(err) {
		t.Errorf("the worktree keeps %s after its last item went (stat err %v)", mmUniversalFile, err)
	}
}

// The pass takes out the user-level file an earlier build left, leaves the
// operator's other rules beside it, and does not write it back.
func TestMMRenderPassRemovesTheGlobalFile(t *testing.T) {
	st := contractMLStore(t)
	if _, err := st.AddMMItem(store.MMItem{Kind: "note", Source: "capture", Title: "a rule for every repo",
		Content: "c", Scope: "universal", CreatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	p := mmGlobalPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(filepath.Dir(p), "own.md")
	for _, f := range []string{p, own} {
		if err := os.WriteFile(f, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	prev := mmRenderLast.Load()
	t.Cleanup(func() { mmRenderLast.Store(prev) })
	now := time.Now()
	for i := range 2 {
		mmRenderLast.Store(0)
		MMRenderPass(st, now.Add(time.Duration(i)*time.Hour))
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("pass %d: %s is there (stat err %v)", i+1, p, err)
		}
	}
	if _, err := os.Stat(own); err != nil {
		t.Errorf("the operator's own rules file went too: %v", err)
	}
}

// Amendment 12: both HTML comment delimiters are escaped in a rendered title —
// an unescaped `<!--` would hide every later line of the rules file.
func TestMMRenderTitleEscapesCommentOpener(t *testing.T) {
	got := mmRenderTitle(store.MMItem{Title: "<!-- --> blocks are stripped"})
	if strings.Contains(got, "<!--") || strings.Contains(got, "-->") {
		t.Fatalf("rendered title still carries a comment delimiter: %q", got)
	}
}

// Amendment 12: a backslash in `dir` is an invalid escape inside the
// double-quoted YAML glob the renderer emits, and the item's `repo` must be
// the checkout's exact directory name rather than ResolveRepo's substring
// match, so a near-miss is refused instead of filed elsewhere. (The rule moved
// from the retired mmValidateCommit to mmValidateItem, which a mind run's
// items pass through, in job 674.)
func TestMMValidateItemRefusesBackslashDirAndFuzzyRepo(t *testing.T) {
	contractMLEnv(t)
	contractMLRepo(t, "kraken")
	item := func() MMProposal {
		return MMProposal{Title: "the daemon, not zeus, watches CI", Scope: "repo", Repo: "kraken",
			Dir: "internal/jobs", Kind: "decision", Body: "kraken serve's PR tracker bumps zeus.",
			Quote: "the daemon, not zeus, watches CI", Source: CaptureSource{Kind: "manual"}}
	}
	c := item()
	c.Dir = `internal\jobs`
	if err := mmValidateItem(&c); err == nil {
		t.Fatal("a dir with a backslash must be refused")
	}
	c = item()
	c.Repo = "krak"
	if err := mmValidateItem(&c); err == nil {
		t.Fatal("a repo that is only a substring of the checkout name must be refused")
	}
	c = item()
	c.Repo = "KRAKEN"
	if err := mmValidateItem(&c); err != nil {
		t.Fatalf("the checkout name is matched case-insensitively: %v", err)
	}
}
