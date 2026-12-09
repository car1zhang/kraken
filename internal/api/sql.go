package api

import (
	"context"
	"net/http"
	"time"
)

// sql.go — POST /api/sql, the route behind `kraken sql`: one read-only SQL
// statement against kraken.db (store.ReadOnlyQuery, which holds the
// read-only guarantee on the connection itself). Owner tier in the gate,
// since the database holds every job, note and pairing row. Not mirror-gated:
// it cannot write.

// sqlQueryTimeout bounds one query. The store has one connection, so a slow
// query holds up every other reader and writer in kraken serve until it ends.
const sqlQueryTimeout = 10 * time.Second

type sqlRequest struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

func sqlHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		webJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req sqlRequest
	if !decodeStrictBody(w, r, &req, "takes query and an optional limit") {
		return
	}
	st, ok := activeStore(w)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), sqlQueryTimeout)
	defer cancel()
	res, err := st.ReadOnlyQuery(ctx, req.Query, req.Limit)
	if err != nil {
		webJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	webJSON(w, http.StatusOK, res)
}
