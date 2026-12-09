package main

// problem_edge_test.go — athena-edge's blind suite for slice "problem" of
// 50-contract.md (simplify-harness): parseProblemArgs' refusals and
// defaults. Written from the contract text alone; the working tree's
// cmd_problem.go was never opened. Dimension: EDGES.

import (
	"testing"
	"time"
)

// Contract: "No args is an error."
func TestBlindEdgeParseProblemNoArgs(t *testing.T) {
	if _, err := parseProblemArgs(nil, "env-slug"); err == nil {
		t.Error("nil args: err = nil, want an error")
	}
	if _, err := parseProblemArgs([]string{}, "env-slug"); err == nil {
		t.Error("empty args: err = nil, want an error")
	}
}

// Contract: "Without `list`, `Text` is the remaining args joined by one
// space, and an empty text is an error."
func TestBlindEdgeParseProblemEmptyTextIsError(t *testing.T) {
	for _, args := range [][]string{
		{""},
		{"--slug", "s"},
	} {
		if _, err := parseProblemArgs(args, "env-slug"); err == nil {
			t.Errorf("args %q: err = nil, want an error (empty text)", args)
		}
	}
}

// Contract: "`--slug <s>` sets `Slug`; without it `Slug` is `envSlug`" —
// including an empty envSlug.
func TestBlindEdgeParseProblemSlugFallsBackToEnv(t *testing.T) {
	cmd, err := parseProblemArgs([]string{"the", "hook", "hung"}, "env-slug")
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if cmd.Slug != "env-slug" || cmd.Text != "the hook hung" || cmd.List {
		t.Fatalf("cmd = %+v, want Slug env-slug, Text \"the hook hung\", List false", cmd)
	}
	cmd, err = parseProblemArgs([]string{"x"}, "")
	if err != nil {
		t.Fatalf("empty env: err = %v", err)
	}
	if cmd.Slug != "" || cmd.Text != "x" {
		t.Fatalf("empty env: cmd = %+v, want Slug \"\", Text x", cmd)
	}
	cmd, err = parseProblemArgs([]string{"--slug", "flag-slug", "a", "b"}, "env-slug")
	if err != nil {
		t.Fatalf("--slug: err = %v", err)
	}
	if cmd.Slug != "flag-slug" || cmd.Text != "a b" {
		t.Fatalf("--slug: cmd = %+v, want Slug flag-slug, Text \"a b\"", cmd)
	}
}

// Contract: Text is the remaining args "joined by one space": an arg that
// itself holds spaces is kept as it is.
func TestBlindEdgeParseProblemJoinKeepsInnerSpacing(t *testing.T) {
	cmd, err := parseProblemArgs([]string{"two  spaces", "next"}, "s")
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if cmd.Text != "two  spaces next" {
		t.Fatalf("Text = %q, want %q", cmd.Text, "two  spaces next")
	}
}

// Contract: "`--since <d>` takes a Go duration and also `<N>d` for days; the
// default is 24h".
func TestBlindEdgeParseProblemListSince(t *testing.T) {
	cases := []struct {
		args []string
		want time.Duration
	}{
		{[]string{"list"}, 24 * time.Hour},
		{[]string{"list", "--since", "1d"}, 24 * time.Hour},
		{[]string{"list", "--since", "3d"}, 72 * time.Hour},
		{[]string{"list", "--since", "30d"}, 720 * time.Hour},
		{[]string{"list", "--since", "90m"}, 90 * time.Minute},
		{[]string{"list", "--since", "2h30m"}, 150 * time.Minute},
		{[]string{"list", "--since", "1s"}, time.Second},
	}
	for _, c := range cases {
		cmd, err := parseProblemArgs(c.args, "env")
		if err != nil {
			t.Errorf("args %q: err = %v", c.args, err)
			continue
		}
		if !cmd.List || cmd.Since != c.want {
			t.Errorf("args %q: List=%v Since=%s, want List=true Since=%s", c.args, cmd.List, cmd.Since, c.want)
		}
		if cmd.Slug != "env" {
			t.Errorf("args %q: Slug %q, want env", c.args, cmd.Slug)
		}
	}
}

// Contract: `list` with `--slug` takes the flag over the env slug, and a
// list carries no text and is not an error for lacking one.
func TestBlindEdgeParseProblemListSlugAndNoText(t *testing.T) {
	cmd, err := parseProblemArgs([]string{"list", "--slug", "other", "--since", "2d"}, "env")
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if !cmd.List || cmd.Slug != "other" || cmd.Since != 48*time.Hour || cmd.Text != "" {
		t.Fatalf("cmd = %+v, want List, Slug other, Since 48h, Text \"\"", cmd)
	}
}
