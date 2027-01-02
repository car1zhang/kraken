package jobs

import (
	"strings"
	"testing"
	"time"

	"kraken/internal/core"
)

// deadSeatSnapshot stores a usage snapshot holding the given pool rows beside
// a healthy main row.
func deadSeatSnapshot(t *testing.T, rows ...core.AccountUsage) {
	t.Helper()
	snap := core.UsageSnapshot{Accounts: append([]core.AccountUsage{{Slug: "main", Email: "main@example.com"}}, rows...)}
	if err := writeUsageSnapshot(snap, UsageSnapshotPath()); err != nil {
		t.Fatal(err)
	}
}

// A bound claude job is launched on its seat unless the snapshot positively
// says that seat cannot log in. A stamp survives a bind that found nothing to
// pick, so a reactivated job can name a seat that has since been logged out,
// and a process pointed at it comes up logged out instead of on main.
func TestClaudeSeatDirDropsASeatTheSnapshotMarksLoggedOut(t *testing.T) {
	cases := []struct {
		name string
		rows []core.AccountUsage
		seed bool
		want bool // true: the seat is delivered
	}{
		{"no snapshot at all", nil, false, true},
		{"seat has no row", []core.AccountUsage{{Slug: "other-seat"}}, true, true},
		{"seat is healthy", []core.AccountUsage{{Slug: "jess-max", Weekly: &core.UsageWindow{}}}, true, true},
		{"seat fetch errored without a verdict", []core.AccountUsage{{Slug: "jess-max", Error: "timeout"}}, true, true},
		{"seat needs reauth", []core.AccountUsage{{Slug: "jess-max", Reauth: true}}, true, false},
		{"seat has no creds", []core.AccountUsage{{Slug: "jess-max", NoCreds: true}}, true, false},
		{"another seat needs reauth", []core.AccountUsage{{Slug: "other-seat", Reauth: true}, {Slug: "jess-max"}}, true, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			contractMREnv(t)
			if c.seed {
				deadSeatSnapshot(t, c.rows...)
			}
			j := &Job{ID: 7, Slug: "seat-job", Repo: "kraken", AccountSlug: "jess-max"}
			wantDir := ""
			if c.want {
				wantDir = slotDir("jess-max")
			}
			if got := claudeSeatDir(j); got != wantDir {
				t.Errorf("claudeSeatDir = %q, want %q", got, wantDir)
			}

			// The shell prefix and MindArgv agree with it; AskArgv has its own test below.
			prefix := accountEnvPrefix(j)
			if has := strings.Contains(prefix, "CLAUDE_SECURESTORAGE_CONFIG_DIR="); has != c.want {
				t.Errorf("accountEnvPrefix = %q, seat delivered = %v, want %v", prefix, has, c.want)
			}
			if !c.want && prefix != "" {
				t.Errorf("accountEnvPrefix = %q, want the empty prefix of an unbound job", prefix)
			}
			_, _, env, err := MindArgv(j, mindModel())
			if err != nil {
				t.Fatalf("MindArgv: %v", err)
			}
			if got := len(contractMRSlotEnv(env)) == 1; got != c.want {
				t.Errorf("MindArgv seat env = %q, delivered = %v, want %v", contractMRSlotEnv(env), got, c.want)
			}
			if j.AccountSlug != "jess-max" {
				t.Errorf("AccountSlug = %q: the stamp must survive so the job returns to its seat", j.AccountSlug)
			}
		})
	}
}

// A codex job's seat is never a claude slot, whatever the claude snapshot says.
func TestClaudeSeatDirIsEmptyForCodexAndUnboundJobs(t *testing.T) {
	contractMREnv(t)
	deadSeatSnapshot(t, core.AccountUsage{Slug: "jess-max"})
	for _, j := range []*Job{nil, {ID: 1, Slug: "unbound"}, {ID: 2, Slug: "cx", AccountSlug: "jess-max", Agent: "codex"}} {
		if got := claudeSeatDir(j); got != "" {
			t.Errorf("claudeSeatDir(%+v) = %q, want empty", j, got)
		}
	}
}

// AskArgv is the third launch that delivers a binding.
func TestAskArgvDropsASeatTheSnapshotMarksLoggedOut(t *testing.T) {
	st := askContractEnv(t)
	j := askContractJob(t, st)
	j.AccountSlug = "jess-max"
	deadSeatSnapshot(t, core.AccountUsage{Slug: "jess-max", Reauth: true})
	_, _, env, err := AskArgv(j, askContractRow(j, askContractRemote, ""), askContractRemote, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := contractMRSlotEnv(env); len(got) != 0 {
		t.Errorf("AskArgv seat env = %q, want none", got)
	}
}

// A zeus launched on main because its seat is logged out picks its model from
// main's usage row, not from the windows the dead seat's row still carries.
func TestZeusLaunchModelReadsMainWhenTheSeatIsLoggedOut(t *testing.T) {
	future := time.Now().Add(48 * time.Hour).UnixMilli()
	row := func(slug, email string, fable float64) core.AccountUsage {
		return core.AccountUsage{
			Slug: slug, Email: email, Session: &core.UsageWindow{}, Weekly: &core.UsageWindow{},
			Models: []core.ModelWindow{{Name: "Fable", Percent: fable, ResetsAt: future}},
		}
	}
	for _, c := range []struct {
		name                 string
		mainFable, seatFable float64
		want                 string
	}{
		{"only the dead seat's Fable is spent", 0, 100, core.ZeusModel},
		{"only main's Fable is spent", 100, 0, core.FableFallbackModel},
	} {
		t.Run(c.name, func(t *testing.T) {
			contractMREnv(t)
			// TestMain stubs launchAccount to nil; this test needs the real lookup.
			prevLaunch, prevMain := launchAccount, mainIdentityEmail
			launchAccount = launchUsageAccount
			mainIdentityEmail = func() string { return "main@example.com" }
			t.Cleanup(func() { launchAccount, mainIdentityEmail = prevLaunch, prevMain })

			seat := row("jess-max", "jess@example.com", c.seatFable)
			seat.Reauth, seat.Stale, seat.Error = true, true, "token refresh failed (reauth required)"
			snap := core.UsageSnapshot{Accounts: []core.AccountUsage{row("main", "main@example.com", c.mainFable), seat}}
			if err := writeUsageSnapshot(snap, UsageSnapshotPath()); err != nil {
				t.Fatal(err)
			}
			j := &Job{ID: 9, Slug: "seat-model", Repo: "kraken", AccountSlug: "jess-max", AccountEmail: "jess@example.com"}
			if got := zeusLaunchModel(j); got != c.want {
				t.Errorf("zeusLaunchModel = %q, want %q", got, c.want)
			}
		})
	}
}
