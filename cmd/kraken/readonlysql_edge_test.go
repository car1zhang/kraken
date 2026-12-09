package main

// readonlysql_edge_test.go — athena-edge's blind suite for slice "sql" of
// 50-contract.md (simplify-harness): formatSQLResult's boundaries. Written
// from the contract text alone; the working tree's cmd_sql.go was never
// opened. Dimension: EDGES (NULL, tab and newline flattening, the truncation
// line, an empty result, the JSON form's single trailing newline).

import (
	"encoding/json"
	"strings"
	"testing"

	"kraken/internal/store"
)

func edgeSQLLines(out string) []string {
	return strings.Split(strings.TrimSuffix(out, "\n"), "\n")
}

// Contract: "a nil value prints `NULL`; a tab or newline inside a value
// prints as one space".
func TestBlindEdgeFormatSQLNullTabNewline(t *testing.T) {
	res := store.QueryResult{
		Columns: []string{"a", "b", "c"},
		Rows: [][]any{
			{nil, "x\ty", "line1\nline2"},
			{"", nil, "\t"},
		},
	}
	lines := edgeSQLLines(formatSQLResult(res, false))
	want := []string{"a\tb\tc", "NULL\tx y\tline1 line2", "\tNULL\t "}
	if len(lines) != len(want) {
		t.Fatalf("lines = %q, want %q", lines, want)
	}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, lines[i], want[i])
		}
	}
}

// Contract: "when `Truncated`, a last line `(truncated at N rows)` where N is
// the number of rows printed".
func TestBlindEdgeFormatSQLTruncatedLine(t *testing.T) {
	res := store.QueryResult{
		Columns:   []string{"x"},
		Rows:      [][]any{{"1"}, {"2"}, {"3"}},
		Truncated: true,
	}
	lines := edgeSQLLines(formatSQLResult(res, false))
	if len(lines) != 5 {
		t.Fatalf("lines = %q, want header, 3 rows, truncation line", lines)
	}
	if lines[4] != "(truncated at 3 rows)" {
		t.Fatalf("last line = %q, want %q", lines[4], "(truncated at 3 rows)")
	}
	one := store.QueryResult{Columns: []string{"x"}, Rows: [][]any{{"1"}}, Truncated: true}
	lines = edgeSQLLines(formatSQLResult(one, false))
	if last := lines[len(lines)-1]; last != "(truncated at 1 rows)" {
		t.Fatalf("one row truncated: last line %q, want %q", last, "(truncated at 1 rows)")
	}
}

// Contract: no truncation line when not Truncated.
func TestBlindEdgeFormatSQLNoTruncationLineWhenComplete(t *testing.T) {
	res := store.QueryResult{Columns: []string{"x"}, Rows: [][]any{{"1"}, {"2"}}}
	out := formatSQLResult(res, false)
	if strings.Contains(out, "truncated") {
		t.Fatalf("complete result printed a truncation line:\n%s", out)
	}
	if lines := edgeSQLLines(out); len(lines) != 3 {
		t.Fatalf("lines = %q, want header + 2 rows", lines)
	}
}

// Contract: an empty result prints the header line alone.
func TestBlindEdgeFormatSQLEmptyRowsHeaderOnly(t *testing.T) {
	res := store.QueryResult{Columns: []string{"id", "slug"}, Rows: [][]any{}}
	lines := edgeSQLLines(formatSQLResult(res, false))
	if len(lines) != 1 || lines[0] != "id\tslug" {
		t.Fatalf("lines = %q, want [\"id\\tslug\"]", lines)
	}
}

// Contract: "JSON form: the JSON encoding of `res` followed by one newline"
// — no truncation line, no plain-text rendering.
func TestBlindEdgeFormatSQLJSONForm(t *testing.T) {
	for _, res := range []store.QueryResult{
		{Columns: []string{"a"}, Rows: [][]any{{nil}, {"x\ty"}}, Truncated: true},
		{Columns: []string{"a"}, Rows: [][]any{}},
	} {
		b, err := json.Marshal(res)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		got := formatSQLResult(res, true)
		if got != string(b)+"\n" {
			t.Errorf("json form = %q, want %q", got, string(b)+"\n")
		}
	}
}
