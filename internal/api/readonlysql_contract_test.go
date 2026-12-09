package api

// readonlysql_contract_test.go — athena-logic's BLIND tests for 50-contract.md
// (simplify-harness), slice sql: sqlHandler at /api/sql. Written from the
// contract text alone. Dimension: LOGIC. The 400 and 405 refusals belong to
// athena-edge.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"kraken/internal/store"
)

type contractSQLResp struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	Truncated bool     `json:"truncated"`
}

func contractSQLPost(t *testing.T, mux *http.ServeMux, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/sql", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func contractSQLMux(t *testing.T) (*http.ServeMux, *store.Store) {
	t.Helper()
	SetMirrorMode(false)
	st := useTestStore(t)
	mux := http.NewServeMux()
	Register(mux)
	return mux, st
}

// Contract: success is 200 with the QueryResult JSON.
func TestBlindLogicSQLHandlerSuccess(t *testing.T) {
	mux, st := contractSQLMux(t)
	if _, err := st.CreateJob(&store.Job{Slug: "sql-visible", Repo: "kraken", Body: "b", State: "blocked"}); err != nil {
		t.Fatal(err)
	}
	rec := contractSQLPost(t, mux, `{"query":"SELECT slug, state FROM jobs WHERE slug = 'sql-visible'","limit":5}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	var out contractSQLResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	want := contractSQLResp{Columns: []string{"slug", "state"}, Rows: [][]any{{"sql-visible", "blocked"}}, Truncated: false}
	if !reflect.DeepEqual(out, want) {
		t.Fatalf("answer = %+v, want %+v", out, want)
	}
}

// Contract: limit is optional, and the store's truncation rule rides the wire.
func TestBlindLogicSQLHandlerLimitAndTruncated(t *testing.T) {
	mux, _ := contractSQLMux(t)
	q := `WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM c WHERE x < 5) SELECT x FROM c`
	rec := contractSQLPost(t, mux, string(mustJSON(t, map[string]any{"query": q, "limit": 3})))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	var out contractSQLResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 3 || !out.Truncated {
		t.Fatalf("limit 3 of 5: %d rows truncated=%v, want 3 truncated", len(out.Rows), out.Truncated)
	}

	rec = contractSQLPost(t, mux, string(mustJSON(t, map[string]any{"query": q})))
	if rec.Code != http.StatusOK {
		t.Fatalf("no limit: status %d, body %s", rec.Code, rec.Body.String())
	}
	out = contractSQLResp{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 5 || out.Truncated {
		t.Fatalf("no limit: %d rows truncated=%v, want 5 not truncated", len(out.Rows), out.Truncated)
	}
}

// Contract: an empty result's rows are [] on the wire, never null.
func TestBlindLogicSQLHandlerEmptyRowsIsArray(t *testing.T) {
	mux, _ := contractSQLMux(t)
	rec := contractSQLPost(t, mux, `{"query":"SELECT id FROM jobs WHERE 1 = 0"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if string(m["rows"]) != "[]" {
		t.Fatalf("rows = %s, want []", m["rows"])
	}
}

// Contract: the route is not mirror-gated, since it cannot write.
func TestBlindLogicSQLHandlerWorksUnderMirrorMode(t *testing.T) {
	mux, _ := contractSQLMux(t)
	SetMirrorMode(true)
	t.Cleanup(func() { SetMirrorMode(false) })
	rec := contractSQLPost(t, mux, `{"query":"SELECT 1 AS one"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("under mirror mode: status %d, body %s, want 200", rec.Code, rec.Body.String())
	}
}

// Contract: the route is owner tier in the request gate.
func TestBlindLogicSQLRouteIsOwnerTier(t *testing.T) {
	if got := policyFor("/api/sql"); got != TierOwner {
		t.Fatalf("policyFor(/api/sql) = %v, want TierOwner", got)
	}
}

// Contract: the handler is sqlHandler (driven directly, without the mux).
func TestBlindLogicSQLHandlerDirect(t *testing.T) {
	SetMirrorMode(false)
	useTestStore(t)
	req := httptest.NewRequest(http.MethodPost, "/api/sql", strings.NewReader(`{"query":"SELECT 2 AS two","limit":1}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	sqlHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var out contractSQLResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out.Columns, []string{"two"}) || len(out.Rows) != 1 || out.Rows[0][0] != float64(2) || out.Truncated {
		t.Fatalf("answer = %+v, want one row [2] under column two", out)
	}
}
