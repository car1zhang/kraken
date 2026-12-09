package api

// problem_edge_test.go — athena-edge's blind suite for slice "problem" of
// 50-contract.md (simplify-harness): the /api/problem route's refusals.
// Written from the contract text alone; the working tree's handler was never
// opened. Dimension: EDGES (bad since, unknown keys, refused text, mirror
// mode, wrong methods, a slug naming no active job, never-null problems).

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kraken/internal/store"
)

func edgeProblemMux(t *testing.T) (*http.ServeMux, *store.Store) {
	t.Helper()
	SetMirrorMode(false)
	t.Cleanup(func() { SetMirrorMode(false) })
	st := useTestStore(t)
	mux := http.NewServeMux()
	Register(mux)
	return mux, st
}

func edgeProblemDo(t *testing.T, mux http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var req *http.Request
	if body == "" {
		req = httptest.NewRequest(method, target, nil)
	} else {
		req = httptest.NewRequest(method, target, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func edgeProblemRows(t *testing.T, st *store.Store) []store.Problem {
	t.Helper()
	rows, err := st.ListProblems(0, "")
	if err != nil {
		t.Fatalf("ListProblems: %v", err)
	}
	return rows
}

func edgeProblemWantJSONError(t *testing.T, what string, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Errorf("%s: status %d (%s), want %d", what, rec.Code, rec.Body.String(), status)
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

// Contract: "a `since` that is not an integer is 400."
func TestBlindEdgeProblemAPIBadSinceIs400(t *testing.T) {
	mux, _ := edgeProblemMux(t)
	for _, since := range []string{"abc", "1.5", "24h", "1e3", "0x10", "12abc"} {
		rec := edgeProblemDo(t, mux, http.MethodGet, "/api/problem?since="+since, "")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("since=%q: status %d (%s), want 400", since, rec.Code, rec.Body.String())
		}
	}
}

// Contract: "answers 200 `{\"problems\":[...]}`, with an empty array and
// never `null` when there are none" — for an empty table, a since past every
// row, and a slug naming nothing.
func TestBlindEdgeProblemAPIEmptyIsArrayNeverNull(t *testing.T) {
	mux, st := edgeProblemMux(t)
	check := func(target string) {
		t.Helper()
		rec := edgeProblemDo(t, mux, http.MethodGet, target, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status %d (%s), want 200", target, rec.Code, rec.Body.String())
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
			t.Fatalf("GET %s: body %q not JSON: %v", target, rec.Body.String(), err)
		}
		raw, ok := m["problems"]
		if !ok {
			t.Fatalf("GET %s: body %s has no \"problems\" key", target, rec.Body.String())
		}
		if strings.TrimSpace(string(raw)) != "[]" {
			t.Fatalf("GET %s: problems = %s, want []", target, raw)
		}
	}
	check("/api/problem")
	if _, err := st.AddProblem(store.Problem{Slug: "a", Text: "x", At: 100}); err != nil {
		t.Fatalf("AddProblem: %v", err)
	}
	check("/api/problem?since=101")
	check("/api/problem?slug=nobody")
}

// Contract: "POST takes exactly {\"slug\",\"session_id\",\"text\"} (an
// unknown key is 400)" — and nothing is stored.
func TestBlindEdgeProblemAPIUnknownKeyIs400(t *testing.T) {
	mux, st := edgeProblemMux(t)
	for _, body := range []string{
		`{"slug":"a","session_id":"s","text":"x","extra":1}`,
		`{"slug":"a","session_id":"s","text":"x","job_id":3}`,
		`{"slug":"a","session_id":"s","text":"x","at":5}`,
		`{"Text":"x","slug":"a","session_id":"s","bogus":true}`,
	} {
		rec := edgeProblemDo(t, mux, http.MethodPost, "/api/problem", body)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("body %s: status %d (%s), want 400", body, rec.Code, rec.Body.String())
		}
	}
	if rows := edgeProblemRows(t, st); len(rows) != 0 {
		t.Fatalf("refused posts stored %d rows, want 0", len(rows))
	}
}

// Contract: "A text refused by the store is 400 with {\"error\":...}":
// empty, whitespace-only, and one rune past the cap.
func TestBlindEdgeProblemAPIRefusedTextIs400JSON(t *testing.T) {
	mux, st := edgeProblemMux(t)
	long := strings.Repeat("é", store.ProblemTextMaxRunes+1)
	for name, text := range map[string]string{"empty": "", "whitespace": "  \n\t ", "past-cap": long} {
		b, _ := json.Marshal(map[string]string{"slug": "a", "session_id": "s", "text": text})
		rec := edgeProblemDo(t, mux, http.MethodPost, "/api/problem", string(b))
		edgeProblemWantJSONError(t, name, rec, http.StatusBadRequest)
	}
	if rows := edgeProblemRows(t, st); len(rows) != 0 {
		t.Fatalf("refused texts stored %d rows, want 0", len(rows))
	}
	// exactly at the cap is accepted
	b, _ := json.Marshal(map[string]string{"slug": "a", "session_id": "s", "text": strings.Repeat("é", store.ProblemTextMaxRunes)})
	rec := edgeProblemDo(t, mux, http.MethodPost, "/api/problem", string(b))
	if rec.Code != http.StatusOK {
		t.Fatalf("text at the cap: status %d (%s), want 200", rec.Code, rec.Body.String())
	}
}

// Contract: "POST under mirror mode is 403 with the body `disabled in mirror
// mode`."
func TestBlindEdgeProblemAPIMirrorPostIs403(t *testing.T) {
	mux, st := edgeProblemMux(t)
	SetMirrorMode(true)
	rec := edgeProblemDo(t, mux, http.MethodPost, "/api/problem", `{"slug":"a","session_id":"s","text":"x"}`)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("mirror POST: status %d (%s), want 403", rec.Code, rec.Body.String())
	}
	if got := strings.TrimSpace(rec.Body.String()); got != "disabled in mirror mode" {
		t.Errorf("mirror POST body = %q, want %q", got, "disabled in mirror mode")
	}
	SetMirrorMode(false)
	if rows := edgeProblemRows(t, st); len(rows) != 0 {
		t.Fatalf("a mirror POST stored %d rows, want 0", len(rows))
	}
}

// Contract: "Any other method is 405."
func TestBlindEdgeProblemAPIOtherMethodsAre405(t *testing.T) {
	mux, st := edgeProblemMux(t)
	for _, m := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch} {
		rec := edgeProblemDo(t, mux, m, "/api/problem", `{"slug":"a","session_id":"s","text":"x"}`)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: status %d (%s), want 405", m, rec.Code, rec.Body.String())
		}
	}
	if rows := edgeProblemRows(t, st); len(rows) != 0 {
		t.Fatalf("other methods stored %d rows, want 0", len(rows))
	}
}

// Contract: "stores the row with `job_id` set to the active job that `slug`
// names or 0 when it names none" — a slug naming no job, an empty slug, and
// the slug of an archived (no longer active) job all store job_id 0.
func TestBlindEdgeProblemAPINoActiveJobStoresZero(t *testing.T) {
	mux, st := edgeProblemMux(t)
	archID, err := st.CreateJob(&store.Job{Slug: "gone", State: "working"})
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	if _, err := st.ArchiveJob(archID); err != nil {
		t.Fatalf("ArchiveJob: %v", err)
	}
	for _, slug := range []string{"never-existed", "", "gone"} {
		b, _ := json.Marshal(map[string]string{"slug": slug, "session_id": "s", "text": "about " + slug})
		rec := edgeProblemDo(t, mux, http.MethodPost, "/api/problem", string(b))
		if rec.Code != http.StatusOK {
			t.Fatalf("slug %q: status %d (%s), want 200", slug, rec.Code, rec.Body.String())
		}
		var resp map[string]int64
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp["id"] <= 0 {
			t.Fatalf("slug %q: body %s, want {\"id\": N>0}", slug, rec.Body.String())
		}
	}
	rows := edgeProblemRows(t, st)
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
	for _, r := range rows {
		if r.JobID != 0 {
			t.Errorf("slug %q stored job_id %d, want 0 (no active job)", r.Slug, r.JobID)
		}
	}
}

// Contract: the active job's id is stored only on an exact slug match — a
// prefix of an active job's slug names no job.
func TestBlindEdgeProblemAPISlugPrefixIsNotAJob(t *testing.T) {
	mux, st := edgeProblemMux(t)
	if _, err := st.CreateJob(&store.Job{Slug: "build-the-thing", State: "working"}); err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	rec := edgeProblemDo(t, mux, http.MethodPost, "/api/problem", `{"slug":"build","session_id":"s","text":"x"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d (%s), want 200", rec.Code, rec.Body.String())
	}
	rows := edgeProblemRows(t, st)
	if len(rows) != 1 || rows[0].JobID != 0 {
		t.Fatalf("rows = %+v, want one row with job_id 0", rows)
	}
}
