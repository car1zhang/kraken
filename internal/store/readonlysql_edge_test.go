package store

// readonlysql_edge_test.go — athena-edge's blind suite for slice "sql" of
// 50-contract.md (simplify-harness): ReadOnlyQuery's refusals and limits.
// Written from the contract text alone; the working tree's implementation
// was never opened. Dimension: EDGES (every write statement refused with the
// database unchanged, multi-statement and empty queries, the trailing
// semicolon, limit clamping and truncation at the boundary, a cancelled
// context). Happy paths are athena-logic's.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func edgeSQLStore(t *testing.T) *Store {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	s, err := Open(filepath.Join(t.TempDir(), "kraken.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

// edgeSQLFingerprint is everything a refused write could have moved: the
// schema text, the user_version, and the kv contents.
func edgeSQLFingerprint(t *testing.T, s *Store) string {
	t.Helper()
	var b strings.Builder
	rows, err := s.DB().Query(`SELECT type, name, COALESCE(sql, '') FROM sqlite_master ORDER BY type, name`)
	if err != nil {
		t.Fatalf("sqlite_master: %v", err)
	}
	for rows.Next() {
		var typ, name, sqlText string
		if err := rows.Scan(&typ, &name, &sqlText); err != nil {
			t.Fatalf("scan: %v", err)
		}
		fmt.Fprintf(&b, "%s|%s|%s\n", typ, name, sqlText)
	}
	rows.Close()
	var v int
	if err := s.DB().QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	fmt.Fprintf(&b, "user_version=%d\n", v)
	kv, err := s.ListKVPrefix("")
	if err != nil {
		t.Fatalf("ListKVPrefix: %v", err)
	}
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	// stable order without importing sort twice over
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	for _, k := range keys {
		fmt.Fprintf(&b, "kv %s=%s\n", k, kv[k])
	}
	return b.String()
}

func edgeSQLSeed(t *testing.T, s *Store) {
	t.Helper()
	for _, k := range []string{"edge:a", "edge:b", "edge:c"} {
		if err := s.SetKV(k, "v-"+k); err != nil {
			t.Fatalf("SetKV: %v", err)
		}
	}
}

// edgeSQLCount builds a query yielding exactly n rows, one column.
func edgeSQLCount(n int) string {
	return fmt.Sprintf(`WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x < %d) SELECT x FROM c`, n)
}

// Contract: `const ReadOnlyMaxRows = 1000`.
func TestBlindEdgeReadOnlyMaxRowsConstant(t *testing.T) {
	if ReadOnlyMaxRows != 1000 {
		t.Fatalf("ReadOnlyMaxRows = %d, want 1000", ReadOnlyMaxRows)
	}
}

// Contract: "Any statement that would change the database returns an error
// and leaves the database unchanged: INSERT, UPDATE, DELETE, DROP, CREATE,
// ALTER, ATTACH, VACUUM, and a PRAGMA that writes. A later ordinary write
// through the same Store still works."
func TestBlindEdgeReadOnlyQueryRefusesEveryWrite(t *testing.T) {
	s := edgeSQLStore(t)
	edgeSQLSeed(t, s)
	attachPath := filepath.Join(t.TempDir(), "attached.db")
	writes := []string{
		`INSERT INTO kv(key, value) VALUES ('edge:new', 'x')`,
		`insert into kv(key, value) values ('edge:lower', 'x')`,
		`   INSERT INTO kv(key, value) VALUES ('edge:space', 'x')`,
		`REPLACE INTO kv(key, value) VALUES ('edge:a', 'replaced')`,
		`UPDATE kv SET value = 'changed' WHERE key = 'edge:a'`,
		`DELETE FROM kv WHERE key = 'edge:b'`,
		`DELETE FROM kv`,
		`WITH doomed AS (SELECT 'edge:c' AS k) DELETE FROM kv WHERE key IN (SELECT k FROM doomed)`,
		`/* leading comment */ DELETE FROM kv`,
		`DROP TABLE kv`,
		`DROP TABLE IF EXISTS problems`,
		`CREATE TABLE edge_new (x INTEGER)`,
		`CREATE INDEX edge_idx ON kv(value)`,
		`CREATE VIEW edge_view AS SELECT 1`,
		`ALTER TABLE kv ADD COLUMN edge_col TEXT`,
		`ALTER TABLE kv RENAME TO kv_renamed`,
		fmt.Sprintf(`ATTACH DATABASE '%s' AS edge_att`, attachPath),
		`VACUUM`,
		`PRAGMA user_version = 7`,
		`PRAGMA user_version=99`,
	}
	before := edgeSQLFingerprint(t, s)
	for _, q := range writes {
		_, err := s.ReadOnlyQuery(context.Background(), q, 0)
		if err == nil {
			t.Errorf("write %q: err = nil, want an error", q)
		}
		if got := edgeSQLFingerprint(t, s); got != before {
			t.Fatalf("write %q changed the database:\nbefore:\n%s\nafter:\n%s", q, before, got)
		}
	}
	if _, err := os.Stat(attachPath); err == nil {
		t.Errorf("ATTACH created %s", attachPath)
	}
	// A later ordinary write through the same Store still works.
	if err := s.SetKV("edge:after", "ok"); err != nil {
		t.Fatalf("SetKV after refused writes: %v", err)
	}
	if v, err := s.GetKV("edge:after"); err != nil || v != "ok" {
		t.Fatalf("GetKV after write = %q, %v; want \"ok\"", v, err)
	}
	if _, err := s.AddProblem(Problem{Slug: "after", Text: "still writable"}); err != nil {
		t.Fatalf("AddProblem after refused writes: %v", err)
	}
}

// Contract: ErrReadOnlyQuery "for an empty query".
func TestBlindEdgeReadOnlyQueryEmptyIsErrReadOnlyQuery(t *testing.T) {
	s := edgeSQLStore(t)
	_, err := s.ReadOnlyQuery(context.Background(), "", 10)
	if !errors.Is(err, ErrReadOnlyQuery) {
		t.Fatalf("empty query: err = %v, want ErrReadOnlyQuery", err)
	}
}

// Contract: ErrReadOnlyQuery "for a query holding more than one statement",
// including when the second statement would write, and the write never runs.
func TestBlindEdgeReadOnlyQueryMultipleStatementsRefused(t *testing.T) {
	s := edgeSQLStore(t)
	edgeSQLSeed(t, s)
	before := edgeSQLFingerprint(t, s)
	for _, q := range []string{
		`SELECT 1; SELECT 2`,
		`SELECT 1; SELECT 2;`,
		`SELECT 1;DELETE FROM kv`,
		`SELECT key FROM kv; DROP TABLE kv;`,
	} {
		_, err := s.ReadOnlyQuery(context.Background(), q, 10)
		if !errors.Is(err, ErrReadOnlyQuery) {
			t.Errorf("query %q: err = %v, want ErrReadOnlyQuery", q, err)
		}
	}
	if got := edgeSQLFingerprint(t, s); got != before {
		t.Fatalf("a multi-statement query changed the database:\nbefore:\n%s\nafter:\n%s", before, got)
	}
}

// Contract: "One trailing semicolon is allowed."
func TestBlindEdgeReadOnlyQueryOneTrailingSemicolonAllowed(t *testing.T) {
	s := edgeSQLStore(t)
	res, err := s.ReadOnlyQuery(context.Background(), `SELECT 1 AS one;`, 10)
	if err != nil {
		t.Fatalf("SELECT 1 AS one; : err = %v, want nil", err)
	}
	if len(res.Rows) != 1 || len(res.Columns) != 1 || res.Columns[0] != "one" {
		t.Fatalf("result = %+v, want one column \"one\" and one row", res)
	}
}

// A semicolon inside a string literal is not a second statement: the query
// holds one statement, so the contract's multi-statement refusal does not
// apply.
func TestBlindEdgeReadOnlyQuerySemicolonInLiteralIsOneStatement(t *testing.T) {
	s := edgeSQLStore(t)
	res, err := s.ReadOnlyQuery(context.Background(), `SELECT 'a;b' AS v`, 10)
	if err != nil {
		t.Fatalf("SELECT 'a;b': err = %v, want nil", err)
	}
	if len(res.Rows) != 1 || len(res.Rows[0]) != 1 || res.Rows[0][0] != "a;b" {
		t.Fatalf("rows = %#v, want [[\"a;b\"]]", res.Rows)
	}
}

// Contract: "`limit <= 0` means 200 ... At most `limit` rows are returned,
// and `Truncated` is true exactly when more existed."
func TestBlindEdgeReadOnlyQueryNonPositiveLimitMeans200(t *testing.T) {
	s := edgeSQLStore(t)
	for _, limit := range []int{0, -1, -500} {
		res, err := s.ReadOnlyQuery(context.Background(), edgeSQLCount(201), limit)
		if err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		if len(res.Rows) != 200 || !res.Truncated {
			t.Errorf("limit %d over 201 rows: got %d rows truncated=%v, want 200 rows truncated=true", limit, len(res.Rows), res.Truncated)
		}
		res, err = s.ReadOnlyQuery(context.Background(), edgeSQLCount(200), limit)
		if err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		if len(res.Rows) != 200 || res.Truncated {
			t.Errorf("limit %d over exactly 200 rows: got %d rows truncated=%v, want 200 rows truncated=false", limit, len(res.Rows), res.Truncated)
		}
	}
}

// Contract: "a limit above `ReadOnlyMaxRows` is clamped to it."
func TestBlindEdgeReadOnlyQueryLimitClampedToMax(t *testing.T) {
	s := edgeSQLStore(t)
	for _, limit := range []int{ReadOnlyMaxRows + 1, 5000, 1 << 30} {
		res, err := s.ReadOnlyQuery(context.Background(), edgeSQLCount(ReadOnlyMaxRows+5), limit)
		if err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		if len(res.Rows) != ReadOnlyMaxRows || !res.Truncated {
			t.Errorf("limit %d: got %d rows truncated=%v, want %d rows truncated=true", limit, len(res.Rows), res.Truncated, ReadOnlyMaxRows)
		}
	}
	// exactly the max: not clamped below it, not truncated when nothing more existed
	res, err := s.ReadOnlyQuery(context.Background(), edgeSQLCount(ReadOnlyMaxRows), ReadOnlyMaxRows)
	if err != nil {
		t.Fatalf("limit max: %v", err)
	}
	if len(res.Rows) != ReadOnlyMaxRows || res.Truncated {
		t.Errorf("limit %d over exactly %d rows: got %d truncated=%v, want all, truncated=false", ReadOnlyMaxRows, ReadOnlyMaxRows, len(res.Rows), res.Truncated)
	}
}

// Contract: Truncated "true exactly when more existed": at limit, limit+1,
// and limit-1 rows.
func TestBlindEdgeReadOnlyQueryTruncatedBoundary(t *testing.T) {
	s := edgeSQLStore(t)
	cases := []struct {
		n, limit, wantRows int
		wantTrunc          bool
	}{
		{n: 5, limit: 5, wantRows: 5, wantTrunc: false},
		{n: 6, limit: 5, wantRows: 5, wantTrunc: true},
		{n: 4, limit: 5, wantRows: 4, wantTrunc: false},
		{n: 2, limit: 1, wantRows: 1, wantTrunc: true},
		{n: 1, limit: 1, wantRows: 1, wantTrunc: false},
	}
	for _, c := range cases {
		res, err := s.ReadOnlyQuery(context.Background(), edgeSQLCount(c.n), c.limit)
		if err != nil {
			t.Fatalf("n=%d limit=%d: %v", c.n, c.limit, err)
		}
		if len(res.Rows) != c.wantRows || res.Truncated != c.wantTrunc {
			t.Errorf("n=%d limit=%d: got %d rows truncated=%v, want %d truncated=%v", c.n, c.limit, len(res.Rows), res.Truncated, c.wantRows, c.wantTrunc)
		}
	}
	// zero rows: never truncated
	res, err := s.ReadOnlyQuery(context.Background(), `SELECT 1 WHERE 0`, 5)
	if err != nil {
		t.Fatalf("empty select: %v", err)
	}
	if len(res.Rows) != 0 || res.Truncated {
		t.Errorf("empty select: %d rows truncated=%v, want 0, false", len(res.Rows), res.Truncated)
	}
}

// Contract: "A cancelled `ctx` returns an error."
func TestBlindEdgeReadOnlyQueryCancelledContext(t *testing.T) {
	s := edgeSQLStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.ReadOnlyQuery(ctx, `SELECT 1`, 10); err == nil {
		t.Fatal("cancelled ctx: err = nil, want an error")
	}
}

// Contract: "A `[]byte` value is returned as a `string`."
func TestBlindEdgeReadOnlyQueryBlobBecomesString(t *testing.T) {
	s := edgeSQLStore(t)
	res, err := s.ReadOnlyQuery(context.Background(), `SELECT x'6869' AS b`, 10)
	if err != nil {
		t.Fatalf("blob select: %v", err)
	}
	if len(res.Rows) != 1 || len(res.Rows[0]) != 1 {
		t.Fatalf("rows = %#v, want one cell", res.Rows)
	}
	got, ok := res.Rows[0][0].(string)
	if !ok || got != "hi" {
		t.Fatalf("blob cell = %#v (%T), want string \"hi\"", res.Rows[0][0], res.Rows[0][0])
	}
}

// Contract: "`Rows` encodes as `[]`, never `null`, when empty."
func TestBlindEdgeReadOnlyQueryEmptyRowsEncodeAsArray(t *testing.T) {
	s := edgeSQLStore(t)
	res, err := s.ReadOnlyQuery(context.Background(), `SELECT 1 AS one WHERE 0`, 10)
	if err != nil {
		t.Fatalf("empty select: %v", err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("unmarshal %s: %v", b, err)
	}
	if string(m["rows"]) != "[]" {
		t.Fatalf("rows encoded as %s, want [] (full %s)", m["rows"], b)
	}
	if string(m["truncated"]) != "false" {
		t.Fatalf("truncated encoded as %s, want false", m["truncated"])
	}
}
