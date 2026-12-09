package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"kraken/internal/util"
)

// cmd_problem.go — `kraken problem "<text>"` and `kraken problem list`: an
// agent reports a problem it hit with the harness itself (a verb that failed,
// a rule that got in the way, a tool that lied), and the dream pass reads the
// reports back. A proxy to kraken serve's /api/problem
// (internal/api/problem.go); the rows live in the problems table
// (internal/store/problems.go).
//
// The slug defaults to KRAKEN_JOB_SLUG, which a zeus spawn exports, and the
// session is the caller's own (mmCallerSession), sent best-effort: a report
// with neither is still stored.

const problemUsage = `usage: kraken problem "<text>" [--slug <slug>]
       kraken problem list [--since 24h|7d] [--slug <slug>]`

// problemCmd is one parsed invocation. Since is only read by List.
type problemCmd struct {
	List  bool
	Slug  string
	Text  string
	Since time.Duration
}

// parseProblemArgs reads what follows `kraken problem`. A first arg of `list`
// selects the read; otherwise every arg that is not a flag is the text,
// joined by one space. --since takes a Go duration or `<N>d` for days.
func parseProblemArgs(args []string, envSlug string) (problemCmd, error) {
	if len(args) == 0 {
		return problemCmd{}, errors.New(problemUsage)
	}
	c := problemCmd{Slug: envSlug, Since: 24 * time.Hour}
	if args[0] == "list" {
		c.List = true
		args = args[1:]
	}
	var words []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; a {
		case "--slug", "--since":
			if i+1 >= len(args) {
				return problemCmd{}, fmt.Errorf("%s needs a value\n%s", a, problemUsage)
			}
			v := args[i+1]
			i++
			if a == "--slug" {
				c.Slug = v
				continue
			}
			d, err := parseProblemSince(v)
			if err != nil {
				return problemCmd{}, err
			}
			c.Since = d
		default:
			words = append(words, a)
		}
	}
	if c.List {
		if len(words) > 0 {
			return problemCmd{}, fmt.Errorf("list takes no text (got %q)\n%s", strings.Join(words, " "), problemUsage)
		}
		return c, nil
	}
	c.Text = strings.Join(words, " ")
	if strings.TrimSpace(c.Text) == "" {
		return problemCmd{}, fmt.Errorf("empty problem text\n%s", problemUsage)
	}
	return c, nil
}

// problemSinceMaxDays caps `<N>d` at ten years, far inside what a
// time.Duration can hold, so the multiply below cannot overflow.
const problemSinceMaxDays = 3650

// parseProblemSince reads a Go duration ("36h", "90m") or a whole number of
// days ("7d", at most problemSinceMaxDays). A negative window is refused.
func parseProblemSince(v string) (time.Duration, error) {
	bad := fmt.Errorf("bad --since %q: want a duration such as 24h, 90m or 7d", v)
	var d time.Duration
	if n, ok := strings.CutSuffix(v, "d"); ok {
		days, err := strconv.Atoi(n)
		if err != nil || days > problemSinceMaxDays {
			return 0, bad
		}
		d = time.Duration(days) * 24 * time.Hour
	} else {
		var err error
		if d, err = time.ParseDuration(v); err != nil {
			return 0, bad
		}
	}
	if d < 0 {
		return 0, bad
	}
	return d, nil
}

func cmdProblem(args []string) {
	c, err := parseProblemArgs(args, strings.TrimSpace(os.Getenv("KRAKEN_JOB_SLUG")))
	if err != nil {
		util.Die("%v", err)
	}
	if c.List {
		out, err := runProblemList(c, time.Now())
		if err != nil {
			util.Die("%v", err)
		}
		writeStdout(out)
		return
	}
	sid, _ := mmCallerSession()
	id, err := runProblemAdd(c, sid)
	if err != nil {
		util.Die("%v", err)
	}
	fmt.Fprintf(os.Stderr, "problem recorded (id %d)\n", id)
}

// runProblemList is GET /api/problem for the window ending now, printed as
// the server's JSON re-indented (indentJSON, watchlist get's reason).
func runProblemList(c problemCmd, now time.Time) ([]byte, error) {
	q := url.Values{}
	q.Set("since", strconv.FormatInt(now.Add(-c.Since).UnixMilli(), 10))
	if c.Slug != "" {
		q.Set("slug", c.Slug)
	}
	return indentJSON(qfGet("/api/problem?" + q.Encode()))
}

// runProblemAdd posts one report and returns the stored row's id.
func runProblemAdd(c problemCmd, sessionID string) (int64, error) {
	body, err := qfPost("/api/problem", map[string]string{
		"slug":       c.Slug,
		"session_id": sessionID,
		"text":       c.Text,
	})
	if err != nil {
		return 0, err
	}
	var resp struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return 0, fmt.Errorf("decode response: %w", err)
	}
	return resp.ID, nil
}
