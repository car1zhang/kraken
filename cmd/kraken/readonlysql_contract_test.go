package main

// readonlysql_contract_test.go — athena-logic's BLIND tests for 50-contract.md
// (simplify-harness), slice sql: formatSQLResult. Written from the contract
// text alone. Dimension: LOGIC.

import (
	"encoding/json"
	"strings"
	"testing"

	"kraken/internal/store"
)

// contractSQLLines splits plain output into lines, tolerating one trailing
// newline (the contract is silent on a final newline in the plain form).
func contractSQLLines(out string) []string {
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

func contractSQLEqualLines(t *testing.T, got string, want []string) {
	t.Helper()
	lines := contractSQLLines(got)
	if len(lines) != len(want) {
		t.Fatalf("output has %d lines, want %d:\n%q", len(lines), len(want), got)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Fatalf("line %d = %q, want %q\nfull output: %q", i+1, lines[i], want[i], got)
		}
	}
}

// Contract: header of columns joined by tabs, then one line per row joined by
// tabs; nil prints NULL.
func TestBlindLogicFormatSQLPlain(t *testing.T) {
	res := store.QueryResult{
		Columns: []string{"slug", "state", "rev"},
		Rows: [][]any{
			{"alpha", "blocked", int64(3)},
			{"beta", nil, int64(1)},
		},
	}
	contractSQLEqualLines(t, formatSQLResult(res, false), []string{
		"slug\tstate\trev",
		"alpha\tblocked\t3",
		"beta\tNULL\t1",
	})
}

// Contract: a tab or newline inside a value prints as one space.
func TestBlindLogicFormatSQLTabsAndNewlinesBecomeSpaces(t *testing.T) {
	res := store.QueryResult{
		Columns: []string{"a", "b"},
		Rows:    [][]any{{"one\ttwo", "line1\nline2"}},
	}
	contractSQLEqualLines(t, formatSQLResult(res, false), []string{
		"a\tb",
		"one two\tline1 line2",
	})
}

// Contract: when Truncated, a last line "(truncated at N rows)", N the number
// of rows printed.
func TestBlindLogicFormatSQLTruncatedFooter(t *testing.T) {
	res := store.QueryResult{
		Columns:   []string{"x"},
		Rows:      [][]any{{int64(1)}, {int64(2)}, {int64(3)}},
		Truncated: true,
	}
	contractSQLEqualLines(t, formatSQLResult(res, false), []string{
		"x",
		"1",
		"2",
		"3",
		"(truncated at 3 rows)",
	})
}

// Contract: no footer when not truncated, and an empty result is the header
// alone.
func TestBlindLogicFormatSQLEmptyIsHeaderOnly(t *testing.T) {
	res := store.QueryResult{Columns: []string{"id", "slug"}, Rows: [][]any{}}
	contractSQLEqualLines(t, formatSQLResult(res, false), []string{"id\tslug"})
}

// Contract: JSON form is the JSON encoding of res followed by one newline.
func TestBlindLogicFormatSQLJSON(t *testing.T) {
	res := store.QueryResult{
		Columns:   []string{"slug", "n"},
		Rows:      [][]any{{"alpha", int64(2)}, {nil, "x"}},
		Truncated: true,
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	want := string(b) + "\n"
	if got := formatSQLResult(res, true); got != want {
		t.Fatalf("JSON form = %q, want %q", got, want)
	}
	if !strings.Contains(want, `"columns":["slug","n"]`) || !strings.Contains(want, `"truncated":true`) {
		t.Fatalf("encoding lacks the contract's keys: %s", want)
	}
}
