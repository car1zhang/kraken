package api

// readonlysql_edge_test.go — athena-edge's blind suite for slice "sql" of
// 50-contract.md (simplify-harness): the /api/sql route's refusals. Written
// from the contract text alone; the working tree's handler was never opened.
// Dimension: EDGES (wrong methods, unknown keys, query errors as JSON 400,
// writes refused through the route, owner tier, not mirror-gated).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kraken/internal/store"
)

func edgeSQLMux(t *testing.T) (*http.ServeMux, *store.Store) {
	t.Helper()
	SetMirrorMode(false)
	t.Cleanup(func() { SetMirrorMode(false) })
	st := useTestStore(t)
	mux := http.NewServeMux()
	Register(mux)
	return mux, st
}

func edgeSQLDo(t *testing.T, mux http.Handler, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, "/api/sql", nil)
	} else {
		req = httptest.NewRequest(method, "/api/sql", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func edgeSQLWantJSONError(t *testing.T, what string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusBadRequest {
		t.Errorf("%s: status %d (%s), want 400", what, rec.Code, rec.Body.String())
		return
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Errorf("%s: body %q is not JSON: %v", what, rec.Body.String(), err)
		return
	}
	if msg, ok := body["error"].(string); !ok || strings.TrimSpace(msg) == "" {
		t.Errorf("%s: body %s, want {\"error\": non-empty string}", what, rec.Body.String())
	}
}

// Contract: "POST only; any other method is 405."
func TestBlindEdgeSQLAPINonPostIs405(t *testing.T) {
	mux, _ := edgeSQLMux(t)
	for _, m := range []string{http.MethodGet, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		rec := edgeSQLDo(t, mux, m, `{"query":"SELECT 1"}`)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: status %d (%s), want 405", m, rec.Code, rec.Body.String())
		}
	}
}

// Contract: "The body is exactly {\"query\",\"limit\"} (`limit` optional; an
// unknown key is 400)."
func TestBlindEdgeSQLAPIUnknownKeyIs400(t *testing.T) {
	mux, _ := edgeSQLMux(t)
	for _, body := range []string{
		`{"query":"SELECT 1","extra":true}`,
		`{"query":"SELECT 1","limit":5,"json":true}`,
		`{"query":"SELECT 1","db":"other"}`,
	} {
		rec := edgeSQLDo(t, mux, http.MethodPost, body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("body %s: status %d (%s), want 400", body, rec.Code, rec.Body.String())
		}
	}
}

// Contract: `limit` is optional — a body with only `query` succeeds.
func TestBlindEdgeSQLAPILimitOptional(t *testing.T) {
	mux, _ := edgeSQLMux(t)
	rec := edgeSQLDo(t, mux, http.MethodPost, `{"query":"SELECT 1 AS one"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var res struct {
		Columns   []string `json:"columns"`
		Rows      [][]any  `json:"rows"`
		Truncated bool     `json:"truncated"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("body %s: %v", rec.Body.String(), err)
	}
	if len(res.Columns) != 1 || res.Columns[0] != "one" || len(res.Rows) != 1 || res.Truncated {
		t.Fatalf("result %s, want one column \"one\", one row, not truncated", rec.Body.String())
	}
}

// Contract: "Any query error is 400 with {\"error\":...}" — an empty query,
// two statements, a syntax error, a missing table, and every kind of write;
// and the database is unchanged after the writes.
func TestBlindEdgeSQLAPIQueryErrorsAre400JSON(t *testing.T) {
	mux, st := edgeSQLMux(t)
	if err := st.SetKV("edge:keep", "v"); err != nil {
		t.Fatalf("SetKV: %v", err)
	}
	queries := []string{
		``,
		`SELECT 1; SELECT 2`,
		`SELEC 1`,
		`SELECT * FROM no_such_table_edge`,
		`INSERT INTO kv(key, value) VALUES ('edge:new', 'x')`,
		`UPDATE kv SET value = 'changed'`,
		`DELETE FROM kv`,
		`DROP TABLE kv`,
		`CREATE TABLE edge_t (x)`,
		`ALTER TABLE kv ADD COLUMN edge_c`,
		`VACUUM`,
		`PRAGMA user_version = 3`,
	}
	for _, q := range queries {
		b, _ := json.Marshal(map[string]any{"query": q, "limit": 10})
		rec := edgeSQLDo(t, mux, http.MethodPost, string(b))
		edgeSQLWantJSONError(t, "query "+q, rec)
	}
	if v, err := st.GetKV("edge:keep"); err != nil || v != "v" {
		t.Fatalf("edge:keep = %q, %v after refused writes; want \"v\"", v, err)
	}
	if _, err := st.GetKV("edge:new"); err == nil {
		t.Fatal("an INSERT through /api/sql landed")
	}
}

// Contract: "It is not mirror-gated, since it cannot write" — a read under
// mirror mode answers 200, and a write under mirror mode is still the query
// error (400), never the mirror 403.
func TestBlindEdgeSQLAPINotMirrorGated(t *testing.T) {
	mux, _ := edgeSQLMux(t)
	SetMirrorMode(true)
	rec := edgeSQLDo(t, mux, http.MethodPost, `{"query":"SELECT 1 AS one","limit":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("mirror read: status %d (%s), want 200", rec.Code, rec.Body.String())
	}
	rec = edgeSQLDo(t, mux, http.MethodPost, `{"query":"DELETE FROM kv"}`)
	edgeSQLWantJSONError(t, "mirror write", rec)
}

// Contract: "The route is owner tier in the request gate."
func TestBlindEdgeSQLAPIOwnerTier(t *testing.T) {
	if got := policyFor("/api/sql"); got != TierOwner {
		t.Fatalf("policyFor(/api/sql) = %s, want owner", tierName(got))
	}
}

// Contract (problem route, shared rule "every new route"): /api/problem is
// registered — the gate's table holds every registered route, so it has a
// floor of its own and is not the fail-closed fallback for an unknown path.
func TestBlindEdgeSQLAndProblemRoutesRegistered(t *testing.T) {
	have := map[string]bool{}
	for _, p := range RoutePatterns() {
		have[p] = true
	}
	for _, want := range []string{"/api/sql", "/api/problem"} {
		if !have[want] {
			t.Errorf("RoutePatterns() lacks %s", want)
		}
	}
}

// Contract: limit clamping reaches the route — a limit above ReadOnlyMaxRows
// returns at most ReadOnlyMaxRows rows, truncated.
func TestBlindEdgeSQLAPILimitClamped(t *testing.T) {
	mux, _ := edgeSQLMux(t)
	q := `WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM c WHERE x < 1005) SELECT x FROM c`
	b, _ := json.Marshal(map[string]any{"query": q, "limit": 100000})
	rec := edgeSQLDo(t, mux, http.MethodPost, string(b))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var res struct {
		Rows      [][]any `json:"rows"`
		Truncated bool    `json:"truncated"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(res.Rows) != store.ReadOnlyMaxRows || !res.Truncated {
		t.Fatalf("got %d rows truncated=%v, want %d truncated=true", len(res.Rows), res.Truncated, store.ReadOnlyMaxRows)
	}
}
