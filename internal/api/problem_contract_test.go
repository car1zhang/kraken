package api

// problem_contract_test.go — athena-logic's BLIND tests for 50-contract.md
// (simplify-harness), slice problem: problemHandler at /api/problem. Written
// from the contract text alone. Dimension: LOGIC (happy paths). The 400, 403
// and 405 refusals belong to athena-edge.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kraken/internal/store"
)

type contractProblemListResp struct {
	Problems []store.Problem `json:"problems"`
}

func contractProblemMux(t *testing.T) (*http.ServeMux, *store.Store) {
	t.Helper()
	SetMirrorMode(false)
	st := useTestStore(t)
	mux := http.NewServeMux()
	Register(mux)
	return mux, st
}

func contractProblemDo(t *testing.T, mux *http.ServeMux, method, target, body string) *httptest.ResponseRecorder {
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

func contractProblemPost(t *testing.T, mux *http.ServeMux, slug, session, text string) int64 {
	t.Helper()
	body := string(mustJSON(t, map[string]string{"slug": slug, "session_id": session, "text": text}))
	rec := contractProblemDo(t, mux, http.MethodPost, "/api/problem", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/problem: status %d, body %s", rec.Code, rec.Body.String())
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("POST answer %q is not JSON: %v", rec.Body.String(), err)
	}
	var id int64
	if err := json.Unmarshal(out["id"], &id); err != nil || id <= 0 {
		t.Fatalf("POST answer %s, want {\"id\":N} with N > 0", rec.Body.String())
	}
	return id
}

func contractProblemGet(t *testing.T, mux *http.ServeMux, query string) contractProblemListResp {
	t.Helper()
	target := "/api/problem"
	if query != "" {
		target += "?" + query
	}
	rec := contractProblemDo(t, mux, http.MethodGet, target, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d, body %s", target, rec.Code, rec.Body.String())
	}
	var out contractProblemListResp
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("GET %s: %v", target, err)
	}
	return out
}

// Contract: GET answers 200 {"problems":[...]}, an empty array and never null.
func TestBlindLogicProblemHandlerEmptyListIsArray(t *testing.T) {
	mux, _ := contractProblemMux(t)
	rec := contractProblemDo(t, mux, http.MethodGet, "/api/problem", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %s", rec.Code, rec.Body.String())
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if string(m["problems"]) != "[]" {
		t.Fatalf("problems = %s, want []", m["problems"])
	}
}

// Contract: POST stores the row with job_id set to the active job the slug
// names, and GET returns it.
func TestBlindLogicProblemHandlerPostResolvesActiveJob(t *testing.T) {
	mux, st := contractProblemMux(t)
	jid, err := st.CreateJob(&store.Job{Slug: "named-job", Repo: "kraken", Body: "b", State: "working"})
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().UnixMilli()
	id := contractProblemPost(t, mux, "named-job", "sess-zeus", "  the bash-lint hook blocked a valid command  ")
	after := time.Now().UnixMilli()

	got := contractProblemGet(t, mux, "slug=named-job")
	if len(got.Problems) != 1 {
		t.Fatalf("problems = %+v, want one", got.Problems)
	}
	p := got.Problems[0]
	if p.ID != id || p.JobID != jid || p.Slug != "named-job" || p.SessionID != "sess-zeus" || p.Text != "the bash-lint hook blocked a valid command" {
		t.Fatalf("row = %+v, want id %d job_id %d and the trimmed text", p, id, jid)
	}
	if p.At < before || p.At > after {
		t.Fatalf("at = %d, want now in [%d, %d]", p.At, before, after)
	}
}

// Contract: job_id is 0 when the slug names no active job.
func TestBlindLogicProblemHandlerUnknownSlugHasJobIDZero(t *testing.T) {
	mux, _ := contractProblemMux(t)
	contractProblemPost(t, mux, "no-such-job", "sess", "reported from outside a job")
	got := contractProblemGet(t, mux, "")
	if len(got.Problems) != 1 || got.Problems[0].JobID != 0 || got.Problems[0].Slug != "no-such-job" {
		t.Fatalf("problems = %+v, want one row with job_id 0 and slug no-such-job", got.Problems)
	}
}

// Contract: GET slug filters exactly; no slug returns every job's rows, oldest
// first (the store's order).
func TestBlindLogicProblemHandlerSlugFilter(t *testing.T) {
	mux, st := contractProblemMux(t)
	if _, err := st.AddProblem(store.Problem{Slug: "alpha", Text: "a1", At: 100}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddProblem(store.Problem{Slug: "beta", Text: "b1", At: 200}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddProblem(store.Problem{Slug: "alpha", Text: "a2", At: 300}); err != nil {
		t.Fatal(err)
	}
	all := contractProblemGet(t, mux, "since=0")
	if len(all.Problems) != 3 || all.Problems[0].Text != "a1" || all.Problems[1].Text != "b1" || all.Problems[2].Text != "a2" {
		t.Fatalf("all = %+v, want a1 b1 a2", all.Problems)
	}
	alpha := contractProblemGet(t, mux, "since=0&slug=alpha")
	if len(alpha.Problems) != 2 || alpha.Problems[0].Text != "a1" || alpha.Problems[1].Text != "a2" {
		t.Fatalf("alpha = %+v, want a1 a2", alpha.Problems)
	}
}

// Contract: GET since (unix millis) keeps rows with at >= since.
func TestBlindLogicProblemHandlerSinceFilter(t *testing.T) {
	mux, st := contractProblemMux(t)
	for _, p := range []store.Problem{{Slug: "s", Text: "old", At: 1000}, {Slug: "s", Text: "edge", At: 2000}, {Slug: "s", Text: "new", At: 3000}} {
		if _, err := st.AddProblem(p); err != nil {
			t.Fatal(err)
		}
	}
	got := contractProblemGet(t, mux, "since=2000")
	if len(got.Problems) != 2 || got.Problems[0].Text != "edge" || got.Problems[1].Text != "new" {
		t.Fatalf("since=2000 = %+v, want edge then new", got.Problems)
	}
}

// Contract: the handler itself is problemHandler (driven directly, without the
// mux) and answers a POST the same way.
func TestBlindLogicProblemHandlerDirect(t *testing.T) {
	SetMirrorMode(false)
	useTestStore(t)
	req := httptest.NewRequest(http.MethodPost, "/api/problem", strings.NewReader(`{"slug":"direct","session_id":"s","text":"x"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	problemHandler(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"id"`) {
		t.Fatalf("status %d body %s, want 200 {\"id\":N}", rec.Code, rec.Body.String())
	}
}
