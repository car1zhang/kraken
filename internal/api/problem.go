package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"kraken/internal/store"
)

// problem.go — /api/problem: the problems an agent reports about the harness
// while it works (`kraken problem "<text>"`), and the read the dream pass
// takes them back through (`kraken problem list`). Rows live in the problems
// table (internal/store/problems.go).
//
// POST is mirror-gated inline, watchlistHandler's shape, so the GET stays
// reachable on a mirror board.

// problemReq is POST /api/problem's whole body. Unknown keys are refused.
type problemReq struct {
	Slug      string `json:"slug"`
	SessionID string `json:"session_id"`
	Text      string `json:"text"`
}

// problemHandler serves GET (list) and POST (report) /api/problem.
func problemHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		problemGet(w, r)
	case http.MethodPost:
		if mirrorModeOn() {
			http.Error(w, "disabled in mirror mode", http.StatusForbidden)
			return
		}
		problemPost(w, r)
	default:
		w.Header().Set("Allow", "GET, POST")
		webJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "GET or POST only"})
	}
}

// problemFieldMaxBytes caps the slug and session_id a POST may carry: both
// are identifiers, and a longer value is a confused caller.
const problemFieldMaxBytes = 256

// problemGet answers {"problems": [...]}, oldest first, with an empty array
// when there are none. `since` (unix millis) and `slug` are optional filters.
func problemGet(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var since int64
	if v := strings.TrimSpace(q.Get("since")); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			webJSON(w, http.StatusBadRequest, map[string]string{"error": "since must be unix millis"})
			return
		}
		since = n
	}
	st, ok := activeStore(w)
	if !ok {
		return
	}
	ps, err := st.ListProblems(since, q.Get("slug"))
	if err != nil {
		webJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	if ps == nil {
		ps = []store.Problem{}
	}
	webJSON(w, http.StatusOK, map[string]any{"problems": ps})
}

// problemPost stores one report. job_id is the active job the slug names, or
// 0 when it names none: a report is never refused for its slug.
func problemPost(w http.ResponseWriter, r *http.Request) {
	var req problemReq
	if !decodeStrictBody(w, r, &req, "takes only slug, session_id and text") {
		return
	}
	if len(req.Slug) > problemFieldMaxBytes || len(req.SessionID) > problemFieldMaxBytes {
		webJSON(w, http.StatusBadRequest, map[string]string{"error": "slug and session_id may be at most 256 bytes"})
		return
	}
	st, ok := activeStore(w)
	if !ok {
		return
	}
	var jobID int64
	if req.Slug != "" {
		j, err := st.GetJobBySlug(req.Slug)
		switch {
		case err == nil:
			jobID = j.ID
		case errors.Is(err, store.ErrNotFound):
		default:
			webJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
	}
	id, err := st.AddProblem(store.Problem{JobID: jobID, Slug: req.Slug, SessionID: req.SessionID, Text: req.Text})
	if err != nil {
		if errors.Is(err, store.ErrProblemText) {
			webJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		webJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	webJSON(w, http.StatusOK, map[string]any{"id": id})
}
