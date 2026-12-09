package main

// problem_contract_test.go — athena-logic's BLIND tests for 50-contract.md
// (simplify-harness), slice problem: parseProblemArgs. Written from the
// contract text alone. Dimension: LOGIC (happy paths). Its error cases (no
// args, empty text) belong to athena-edge.

import (
	"testing"
	"time"
)

func contractParseProblem(t *testing.T, args []string, envSlug string) problemCmd {
	t.Helper()
	c, err := parseProblemArgs(args, envSlug)
	if err != nil {
		t.Fatalf("parseProblemArgs(%q, %q): %v", args, envSlug, err)
	}
	return c
}

// Contract: without list, Text is the remaining args joined by one space, and
// Slug defaults to envSlug.
func TestBlindLogicParseProblemTextJoinsArgs(t *testing.T) {
	c := contractParseProblem(t, []string{"the", "recall", "hook", "timed out"}, "job-from-env")
	if c.List {
		t.Fatal("List set without list")
	}
	if c.Text != "the recall hook timed out" {
		t.Fatalf("Text = %q, want %q", c.Text, "the recall hook timed out")
	}
	if c.Slug != "job-from-env" {
		t.Fatalf("Slug = %q, want the env slug", c.Slug)
	}
}

// Contract: one quoted argument is the text as given.
func TestBlindLogicParseProblemSingleArg(t *testing.T) {
	c := contractParseProblem(t, []string{"bash-lint blocked a valid heredoc"}, "")
	if c.Text != "bash-lint blocked a valid heredoc" || c.List {
		t.Fatalf("got %+v", c)
	}
}

// Contract: --slug <s> sets Slug over envSlug.
func TestBlindLogicParseProblemSlugFlagOverridesEnv(t *testing.T) {
	c := contractParseProblem(t, []string{"--slug", "other-job", "flaky", "test"}, "job-from-env")
	if c.Slug != "other-job" {
		t.Fatalf("Slug = %q, want other-job", c.Slug)
	}
	if c.Text != "flaky test" {
		t.Fatalf("Text = %q, want %q", c.Text, "flaky test")
	}
}

// Contract: first arg list sets List; default Since is 24h; Slug from env.
func TestBlindLogicParseProblemListDefaults(t *testing.T) {
	c := contractParseProblem(t, []string{"list"}, "job-from-env")
	if !c.List {
		t.Fatal("List not set")
	}
	if c.Since != 24*time.Hour {
		t.Fatalf("Since = %v, want 24h", c.Since)
	}
	if c.Slug != "job-from-env" {
		t.Fatalf("Slug = %q, want the env slug", c.Slug)
	}
}

// Contract: --since takes a Go duration and also <N>d for days.
func TestBlindLogicParseProblemListSince(t *testing.T) {
	cases := []struct {
		arg  string
		want time.Duration
	}{
		{"90m", 90 * time.Minute},
		{"36h", 36 * time.Hour},
		{"1h30m", 90 * time.Minute},
		{"3d", 72 * time.Hour},
		{"1d", 24 * time.Hour},
		{"14d", 14 * 24 * time.Hour},
	}
	for _, c := range cases {
		got := contractParseProblem(t, []string{"list", "--since", c.arg}, "")
		if !got.List || got.Since != c.want {
			t.Errorf("--since %s: %+v, want List with Since %v", c.arg, got, c.want)
		}
	}
}

// Contract: list with both flags.
func TestBlindLogicParseProblemListBothFlags(t *testing.T) {
	c := contractParseProblem(t, []string{"list", "--since", "2d", "--slug", "named"}, "env")
	if !c.List || c.Since != 48*time.Hour || c.Slug != "named" {
		t.Fatalf("got %+v, want List, Since 48h, Slug named", c)
	}
	c = contractParseProblem(t, []string{"list", "--slug", "named"}, "env")
	if !c.List || c.Since != 24*time.Hour || c.Slug != "named" {
		t.Fatalf("got %+v, want List, Since 24h, Slug named", c)
	}
}

// Contract: list with no env slug and no flag leaves Slug empty (every job).
func TestBlindLogicParseProblemListNoSlug(t *testing.T) {
	c := contractParseProblem(t, []string{"list"}, "")
	if !c.List || c.Slug != "" {
		t.Fatalf("got %+v, want List with an empty Slug", c)
	}
}
