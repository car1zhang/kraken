package store

// readonlysql_contract_test.go — athena-logic's BLIND tests for 50-contract.md
// (simplify-harness), slice sql: store.QueryResult, ReadOnlyMaxRows and
// (*Store).ReadOnlyQuery. Written from the contract text alone. Dimension:
// LOGIC. ErrReadOnlyQuery's empty and multi-statement refusals belong to
// athena-edge.

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func contractSQLQuery(t *testing.T, s *Store, q string, limit int) QueryResult {
	t.Helper()
	res, err := s.ReadOnlyQuery(context.Background(), q, limit)
	if err != nil {
		t.Fatalf("ReadOnlyQuery(%q, %d): %v", q, limit, err)
	}
	return res
}

// contractSQLSeries is a query yielding n rows, 1..n, in one column x.
func contractSQLSeries(n int) string {
	return fmt.Sprintf(`WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM c WHERE x < %d) SELECT x FROM c`, n)
}

// Contract: ReadOnlyMaxRows = 1000.
func TestBlindLogicReadOnlyMaxRowsIs1000(t *testing.T) {
	if ReadOnlyMaxRows != 1000 {
		t.Fatalf("ReadOnlyMaxRows = %d, want 1000", ReadOnlyMaxRows)
	}
}

// Contract: JSON keys columns, rows, truncated; Rows encodes as [] when empty.
func TestBlindLogicQueryResultJSONKeysAndEmptyRows(t *testing.T) {
	s := openTest(t)
	res := contractSQLQuery(t, s, `SELECT id, slug FROM jobs WHERE 1 = 0`, 10)
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if want := []string{"columns", "rows", "truncated"}; !reflect.DeepEqual(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	if string(m["rows"]) != "[]" {
		t.Fatalf("empty rows encode as %s, want []", m["rows"])
	}
	if string(m["truncated"]) != "false" {
		t.Fatalf("truncated = %s, want false", m["truncated"])
	}
	if !reflect.DeepEqual(res.Columns, []string{"id", "slug"}) {
		t.Fatalf("columns of an empty result = %v, want [id slug]", res.Columns)
	}
}

// Contract: Columns is in select order; a []byte value comes back as string.
func TestBlindLogicReadOnlyQueryColumnsOrderAndBytesAsString(t *testing.T) {
	s := openTest(t)
	res := contractSQLQuery(t, s, `SELECT 'z' AS zed, CAST('hello' AS BLOB) AS blobby, 7 AS alpha`, 10)
	if !reflect.DeepEqual(res.Columns, []string{"zed", "blobby", "alpha"}) {
		t.Fatalf("columns = %v, want [zed blobby alpha]", res.Columns)
	}
	if len(res.Rows) != 1 || len(res.Rows[0]) != 3 {
		t.Fatalf("rows = %v, want one row of three", res.Rows)
	}
	got, ok := res.Rows[0][1].(string)
	if !ok || got != "hello" {
		t.Fatalf("blob value = %#v (%T), want string \"hello\"", res.Rows[0][1], res.Rows[0][1])
	}
	if res.Truncated {
		t.Fatal("one row under a limit of 10 reported truncated")
	}
}

// Contract: reads real tables (a job row reads back).
func TestBlindLogicReadOnlyQueryReadsJobs(t *testing.T) {
	s := openTest(t)
	if _, err := s.CreateJob(&Job{Slug: "visible", Repo: "kraken", Body: "b", State: "blocked"}); err != nil {
		t.Fatal(err)
	}
	res := contractSQLQuery(t, s, `SELECT slug, state FROM jobs WHERE slug = 'visible'`, 0)
	if len(res.Rows) != 1 {
		t.Fatalf("rows = %v, want one", res.Rows)
	}
	if fmt.Sprint(res.Rows[0][0]) != "visible" || fmt.Sprint(res.Rows[0][1]) != "blocked" {
		t.Fatalf("row = %v, want [visible blocked]", res.Rows[0])
	}
}

// Contract: limit <= 0 means 200; Truncated true exactly when more existed.
func TestBlindLogicReadOnlyQueryDefaultLimitIs200(t *testing.T) {
	s := openTest(t)
	for _, limit := range []int{0, -5} {
		res := contractSQLQuery(t, s, contractSQLSeries(300), limit)
		if len(res.Rows) != 200 || !res.Truncated {
			t.Fatalf("limit %d: %d rows truncated=%v, want 200 rows truncated", limit, len(res.Rows), res.Truncated)
		}
	}
}

// Contract: a limit above ReadOnlyMaxRows is clamped to it.
func TestBlindLogicReadOnlyQueryClampsLimitToMax(t *testing.T) {
	s := openTest(t)
	res := contractSQLQuery(t, s, contractSQLSeries(1500), 5000)
	if len(res.Rows) != 1000 || !res.Truncated {
		t.Fatalf("%d rows truncated=%v, want 1000 rows truncated", len(res.Rows), res.Truncated)
	}
}

// Contract: at most limit rows, Truncated exactly when more existed.
func TestBlindLogicReadOnlyQueryTruncatedExactly(t *testing.T) {
	s := openTest(t)
	exact := contractSQLQuery(t, s, contractSQLSeries(10), 10)
	if len(exact.Rows) != 10 || exact.Truncated {
		t.Fatalf("10 of 10: %d rows truncated=%v, want 10 not truncated", len(exact.Rows), exact.Truncated)
	}
	over := contractSQLQuery(t, s, contractSQLSeries(11), 10)
	if len(over.Rows) != 10 || !over.Truncated {
		t.Fatalf("11 under 10: %d rows truncated=%v, want 10 truncated", len(over.Rows), over.Truncated)
	}
	under := contractSQLQuery(t, s, contractSQLSeries(3), 10)
	if len(under.Rows) != 3 || under.Truncated {
		t.Fatalf("3 under 10: %d rows truncated=%v, want 3 not truncated", len(under.Rows), under.Truncated)
	}
	// first rows, in query order
	if fmt.Sprint(over.Rows[0][0]) != "1" || fmt.Sprint(over.Rows[9][0]) != "10" {
		t.Fatalf("rows = %v, want 1..10", over.Rows)
	}
}

// Contract: one trailing semicolon is allowed.
func TestBlindLogicReadOnlyQueryTrailingSemicolon(t *testing.T) {
	s := openTest(t)
	res := contractSQLQuery(t, s, `SELECT 1 AS one;`, 5)
	if !reflect.DeepEqual(res.Columns, []string{"one"}) || len(res.Rows) != 1 || fmt.Sprint(res.Rows[0][0]) != "1" {
		t.Fatalf("result = %+v, want one row [1] under column one", res)
	}
}

// Contract: a cancelled ctx returns an error.
func TestBlindLogicReadOnlyQueryCancelledContext(t *testing.T) {
	s := openTest(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.ReadOnlyQuery(ctx, `SELECT 1`, 5); err == nil {
		t.Fatal("a cancelled context returned no error")
	}
}

// Contract: any statement that would change the database returns an error and
// leaves the database unchanged; a later ordinary write through the same
// Store still works.
func TestBlindLogicReadOnlyQueryRefusesEveryWrite(t *testing.T) {
	s := openTest(t)
	if _, err := s.DB().Exec(`CREATE TABLE contract_probe (a INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO contract_probe (a) VALUES (1), (2)`); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := s.DB().QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	attachPath := filepath.Join(t.TempDir(), "other.db")

	writes := []string{
		`INSERT INTO contract_probe (a) VALUES (3)`,
		`UPDATE contract_probe SET a = 99`,
		`DELETE FROM contract_probe`,
		`DROP TABLE contract_probe`,
		`CREATE TABLE contract_new (b INTEGER)`,
		`ALTER TABLE contract_probe ADD COLUMN c INTEGER`,
		`ATTACH DATABASE '` + attachPath + `' AS contract_other`,
		`VACUUM`,
		`PRAGMA user_version = 999`,
	}
	for _, q := range writes {
		if _, err := s.ReadOnlyQuery(context.Background(), q, 10); err == nil {
			t.Errorf("ReadOnlyQuery(%q) returned no error", q)
		}
		contractSQLAssertUnchanged(t, s, q, version)
	}

	// a later ordinary write through the same Store still works
	if _, err := s.DB().Exec(`INSERT INTO contract_probe (a) VALUES (3)`); err != nil {
		t.Fatalf("ordinary write after the refusals: %v", err)
	}
	if _, err := s.CreateJob(&Job{Slug: "after-sql", Repo: "kraken", Body: "b", State: ""}); err != nil {
		t.Fatalf("CreateJob after the refusals: %v", err)
	}
	var n int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM contract_probe`).Scan(&n); err != nil || n != 3 {
		t.Fatalf("probe rows = %d (%v), want 3", n, err)
	}
}

func contractSQLAssertUnchanged(t *testing.T, s *Store, q string, version int) {
	t.Helper()
	var n, sum int
	if err := s.DB().QueryRow(`SELECT COUNT(*), COALESCE(SUM(a), 0) FROM contract_probe`).Scan(&n, &sum); err != nil {
		t.Fatalf("after %q: probe table unreadable: %v", q, err)
	}
	if n != 2 || sum != 3 {
		t.Fatalf("after %q: probe rows = %d sum %d, want 2 rows summing to 3", q, n, sum)
	}
	var cols int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM pragma_table_info('contract_probe')`).Scan(&cols); err != nil || cols != 1 {
		t.Fatalf("after %q: probe has %d columns (%v), want 1", q, cols, err)
	}
	var newTables int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'contract_new'`).Scan(&newTables); err != nil || newTables != 0 {
		t.Fatalf("after %q: contract_new exists (%d, %v)", q, newTables, err)
	}
	var v int
	if err := s.DB().QueryRow(`PRAGMA user_version`).Scan(&v); err != nil || v != version {
		t.Fatalf("after %q: user_version = %d (%v), want %d", q, v, err, version)
	}
}
