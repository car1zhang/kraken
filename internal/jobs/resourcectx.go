package jobs

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"kraken/internal/core"
	"kraken/internal/store"
)

// resourcectx.go — the resource block: two lines on the lead's next prompt
// saying how full its context is, how much of its account is left and how
// long the job has run, plus one sentence of advice drawn from those numbers.
//
// It rides the recall channel (Recall appends it for the job's lead session on
// every UserPromptSubmit firing) and is never recorded as delivered: it is a
// reading of live gauges, so the next prompt simply gets the next reading.

// resourceHeader opens the block's first line.
const resourceHeader = "[kraken resources] "

// resourceFillMaxAge is how old a context report may be and still be printed.
// The statusline reports on every render, so an older one belongs to a
// session that has stopped rendering and would state a fill that is gone.
const resourceFillMaxAge = 5 * time.Minute

// The advice sentences, most urgent first. resourceBlock picks exactly one.
const (
	resourceAdviceContext = "Context is nearly full: finish the current step and hand off."
	resourceAdviceAccount = "The account is nearly out: finish fast and start no new fan-out."
	resourceAdviceRoom    = "There is headroom: use it."
)

// resourceContextMargin is how many points below the handoff threshold the
// context advice starts, and resourceAccountHigh the account window at which
// the account advice does.
const (
	resourceContextMargin = 10
	resourceAccountHigh   = 90
)

// resourceBlock renders the block from its inputs, or "" when none of its
// three parts applies. Pure: every input is passed in, so the formatting is
// testable without a store.
func resourceBlock(fill CellContext, haveFill bool, acct *core.AccountUsage, startedAt, now time.Time) string {
	var parts []string

	ctxShown := false
	ctxPct := 0
	threshold := int(math.Round(HandoffThreshold()))
	if haveFill && now.Sub(time.UnixMilli(fill.At)) <= resourceFillMaxAge {
		ctxShown = true
		ctxPct = int(math.Round(fill.Pct))
		parts = append(parts, fmt.Sprintf("context %d%% used (auto-handoff at %d%%)", ctxPct, threshold))
	}

	acctHigh := false
	if acct != nil {
		var windows []string
		add := func(name string, pct float64) {
			n := int(math.Round(pct))
			if n >= resourceAccountHigh {
				acctHigh = true
			}
			windows = append(windows, fmt.Sprintf("%s %d%%", name, n))
		}
		if acct.Session != nil {
			add("session", acct.Session.Percent)
		}
		if acct.Weekly != nil {
			add("weekly", acct.Weekly.Percent)
		}
		for _, m := range acct.Models {
			if strings.Contains(strings.ToLower(m.Name), "fable") {
				add("fable", m.Percent)
				break
			}
		}
		if len(windows) > 0 {
			part := "account " + acct.Slug + ": " + strings.Join(windows, ", ")
			if acct.Stale {
				part += " (stale)"
			}
			parts = append(parts, part)
		}
	}

	if !startedAt.IsZero() {
		parts = append(parts, "job running "+resourceDuration(now.Sub(startedAt)))
	}

	if len(parts) == 0 {
		return ""
	}
	advice := resourceAdviceRoom
	switch {
	case ctxShown && ctxPct >= threshold-resourceContextMargin:
		advice = resourceAdviceContext
	case acctHigh:
		advice = resourceAdviceAccount
	}
	return resourceHeader + strings.Join(parts, " · ") + "\n" + advice
}

// resourceDuration prints a run time as XhYYm from one hour up and Ym below
// it, truncated to the minute. A negative span (a clock step, or a creation
// stamp from another machine's clock) prints as 0m.
func resourceDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	mins := int(d / time.Minute)
	if mins >= 60 {
		return fmt.Sprintf("%dh%02dm", mins/60, mins%60)
	}
	return fmt.Sprintf("%dm", mins)
}

// ResourceContext reads the block's inputs for one session of a job and
// renders it. A failed or missing read drops that part only; nothing here
// returns error text, since the result goes straight into an agent's context.
func ResourceContext(st *store.Store, job *store.Job, sessionID string, now time.Time) string {
	if st == nil || job == nil {
		return ""
	}
	fill, haveFill := ReadCellContext(st, job.ID, strings.TrimSpace(sessionID))
	var started time.Time
	if job.CreatedAt > 0 {
		started = time.UnixMilli(job.CreatedAt)
	}
	return resourceBlock(fill, haveFill, resourceAccount(st, job.AccountSlug), started, now)
}

// resourceAccount picks the usage row for an account slug from the snapshot,
// or the row marked Current when slug is empty (an unbound job runs on the
// machine's main login). nil when there is no snapshot or no such row.
//
// The snapshot is st's kv row, the one ReadUsageSnapshot reads when a store
// is active; like it, this never reads the file when a store is wired.
func resourceAccount(st *store.Store, slug string) *core.AccountUsage {
	snap, ok := resourceUsageSnapshot(st)
	if !ok {
		return nil
	}
	slug = strings.TrimSpace(slug)
	for i := range snap.Accounts {
		a := &snap.Accounts[i]
		if (slug != "" && a.Slug == slug) || (slug == "" && a.Current) {
			return a
		}
	}
	return nil
}

func resourceUsageSnapshot(st *store.Store) (core.UsageSnapshot, bool) {
	raw, err := st.GetKV(usageSnapshotKVKey)
	if err != nil || raw == "" {
		return core.UsageSnapshot{}, false
	}
	var snap core.UsageSnapshot
	if json.Unmarshal([]byte(raw), &snap) != nil {
		return core.UsageSnapshot{}, false
	}
	return snap, true
}
