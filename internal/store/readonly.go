package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	sqlite3 "github.com/mattn/go-sqlite3"
)

// readonly.go — ReadOnlyQuery, the one way an agent reads kraken.db with SQL
// of its own (`kraken sql`, POST /api/sql). The read-only guarantee comes from
// the connection, never from the query text: the statement runs on the
// store's own pooled connection, held exclusively for the call, with three
// SQLite-level locks on it at once:
//
//   - PRAGMA query_only, so any step that would write the file fails;
//   - an explicit deferred transaction that is always rolled back, so nothing
//     can persist even past the other two (and ATTACH, DETACH and VACUUM
//     refuse to run inside a transaction at all);
//   - an authorizer that allows only reads, functions and a short list of
//     introspection pragmas, so every write, schema change, transaction verb
//     and value-setting pragma is refused when SQLite prepares it.
//
// None of the three is taken off: the connection is discarded rather than
// returned to the pool, so no later writer ever gets one that was read-only
// and the authorizer's callback handle (which go-sqlite3 keeps until the
// connection closes) never piles up. The pool opens a fresh connection on the
// next use, and every pragma the store relies on is a DSN parameter, applied
// again on that open. The one piece of text handling here is
// splitStatement, which only finds where the first statement ends so a second
// one can be refused; it decides nothing about safety.

// QueryResult is one read: the columns in select order and at most the
// limit's rows, with Truncated set exactly when more rows existed.
type QueryResult struct {
	Columns   []string `json:"columns"`
	Rows      [][]any  `json:"rows"`
	Truncated bool     `json:"truncated"`
}

// MarshalJSON encodes empty Columns and Rows as [] rather than null, however
// the value was built.
func (r QueryResult) MarshalJSON() ([]byte, error) {
	type plain QueryResult
	p := plain(r)
	if p.Columns == nil {
		p.Columns = []string{}
	}
	if p.Rows == nil {
		p.Rows = [][]any{}
	}
	return json.Marshal(p)
}

// ReadOnlyMaxRows caps the limit a caller may ask for.
const ReadOnlyMaxRows = 1000

// readOnlyDefaultRows is the limit when the caller names none.
const readOnlyDefaultRows = 200

// ErrReadOnlyQuery refuses an empty query or one holding more than one
// statement.
var ErrReadOnlyQuery = errors.New("read-only query must be exactly one statement")

// sqliteRecursive is SQLITE_RECURSIVE (a WITH RECURSIVE query), which the
// driver does not export.
const sqliteRecursive = 33

// readPragmas are the pragmas the authorizer lets through with no value.
// Anything else (wal_checkpoint, optimize, incremental_vacuum, ...) is denied.
var readPragmas = map[string]bool{
	"application_id": true, "collation_list": true, "compile_options": true,
	"data_version": true, "database_list": true, "encoding": true,
	"foreign_key_check": true, "foreign_key_list": true, "foreign_keys": true,
	"freelist_count": true, "function_list": true, "index_info": true,
	"index_list": true, "index_xinfo": true, "integrity_check": true,
	"journal_mode": true, "module_list": true, "page_count": true,
	"page_size": true, "pragma_list": true, "quick_check": true,
	"schema_version": true, "table_info": true, "table_list": true,
	"table_xinfo": true, "user_version": true,
}

// argPragmas are the read pragmas whose argument names a table or index
// rather than a new value, so they are allowed with one.
var argPragmas = map[string]bool{
	"foreign_key_check": true, "foreign_key_list": true, "index_info": true,
	"index_list": true, "index_xinfo": true, "integrity_check": true,
	"quick_check": true, "table_info": true, "table_list": true,
	"table_xinfo": true,
}

// readOnlyAuthorizer is the SQLite authorizer held on the connection while
// the caller's statement is prepared.
func readOnlyAuthorizer(op int, arg1, arg2, _ string) int {
	switch op {
	case sqlite3.SQLITE_SELECT, sqlite3.SQLITE_READ, sqlite3.SQLITE_FUNCTION, sqliteRecursive:
		return sqlite3.SQLITE_OK
	case sqlite3.SQLITE_PRAGMA:
		name := strings.ToLower(arg1)
		if !readPragmas[name] {
			return sqlite3.SQLITE_DENY
		}
		if arg2 != "" && !argPragmas[name] {
			return sqlite3.SQLITE_DENY
		}
		return sqlite3.SQLITE_OK
	}
	return sqlite3.SQLITE_DENY
}

// ReadOnlyQuery runs one SQL statement against kraken.db and returns its rows.
// Any statement that would change the database fails and changes nothing.
// limit <= 0 means 200, and a limit above ReadOnlyMaxRows is clamped to it.
func (s *Store) ReadOnlyQuery(ctx context.Context, query string, limit int) (QueryResult, error) {
	stmt, ok := splitStatement(query)
	if !ok {
		return QueryResult{}, ErrReadOnlyQuery
	}
	if limit <= 0 {
		limit = readOnlyDefaultRows
	}
	if limit > ReadOnlyMaxRows {
		limit = ReadOnlyMaxRows
	}
	if err := ctx.Err(); err != nil {
		return QueryResult{}, err
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return QueryResult{}, err
	}
	// Whatever happens, this connection is never reused: returning
	// driver.ErrBadConn from Raw makes database/sql close it instead of
	// putting it back in the pool. Closing it also rolls back the open
	// transaction and frees the authorizer's callback handle.
	defer func() {
		_ = conn.Raw(func(any) error { return driver.ErrBadConn })
		_ = conn.Close()
	}()
	return runReadOnly(ctx, conn, stmt, limit)
}

// runReadOnly does the locked read on conn. It takes nothing off again: the
// caller discards the connection.
func runReadOnly(ctx context.Context, conn *sql.Conn, stmt string, limit int) (QueryResult, error) {
	bg := context.Background()
	if _, err := conn.ExecContext(bg, "PRAGMA query_only = 1"); err != nil {
		return QueryResult{}, fmt.Errorf("read-only setup: %w", err)
	}
	if _, err := conn.ExecContext(bg, "BEGIN DEFERRED"); err != nil {
		return QueryResult{}, fmt.Errorf("read-only setup: %w", err)
	}
	err := conn.Raw(func(dc any) error {
		c, ok := dc.(*sqlite3.SQLiteConn)
		if !ok {
			return fmt.Errorf("unexpected driver connection %T", dc)
		}
		c.RegisterAuthorizer(readOnlyAuthorizer)
		return nil
	})
	if err != nil {
		return QueryResult{}, fmt.Errorf("read-only setup: %w", err)
	}
	return collectRows(ctx, conn, stmt, limit)
}

// collectRows runs stmt and reads at most limit rows, plus one more to learn
// whether the result was truncated.
func collectRows(ctx context.Context, conn *sql.Conn, stmt string, limit int) (QueryResult, error) {
	// go-sqlite3 interrupts a step only while it is running: entering a step
	// with ctx already done makes its interrupt a no-op and the step is then
	// waited on forever, holding the store's one connection. So ctx is checked
	// here and before every rows.Next.
	if err := ctx.Err(); err != nil {
		return QueryResult{}, err
	}
	rows, err := conn.QueryContext(ctx, stmt)
	if err != nil {
		var serr sqlite3.Error
		if errors.As(err, &serr) && serr.Code == sqlite3.ErrAuth {
			return QueryResult{}, fmt.Errorf("refused: the statement would change the database or uses a pragma that is not read-only (%w)", err)
		}
		return QueryResult{}, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return QueryResult{}, err
	}
	res := QueryResult{Columns: cols, Rows: [][]any{}}
	if res.Columns == nil {
		res.Columns = []string{}
	}
	for {
		if err := ctx.Err(); err != nil {
			return QueryResult{}, err
		}
		if !rows.Next() {
			break
		}
		if len(res.Rows) == limit {
			res.Truncated = true
			break
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return QueryResult{}, err
		}
		for i, v := range vals {
			if b, ok := v.([]byte); ok {
				vals[i] = string(b)
			}
		}
		res.Rows = append(res.Rows, vals)
	}
	if err := rows.Err(); err != nil {
		return QueryResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return QueryResult{}, err
	}
	return res, nil
}

// splitStatement returns the query's one statement without its trailing
// semicolon. ok is false when the query holds no statement or more than one.
// It lexes only far enough to skip string literals, quoted identifiers and
// comments while looking for a semicolon.
func splitStatement(q string) (string, bool) {
	end := -1 // index of the first top-level ';'
	sawCode := false
	for i := 0; i < len(q); i++ {
		c := q[i]
		switch {
		case c == '-' && i+1 < len(q) && q[i+1] == '-':
			for i < len(q) && q[i] != '\n' {
				i++
			}
			continue
		case c == '/' && i+1 < len(q) && q[i+1] == '*':
			j := strings.Index(q[i+2:], "*/")
			if j < 0 {
				i = len(q)
			} else {
				i += 2 + j + 1
			}
			continue
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			continue
		}
		if end >= 0 {
			// code after the first statement's semicolon: a second statement
			// (a second bare ';' counts too)
			return "", false
		}
		if c == ';' {
			if !sawCode {
				return "", false
			}
			end = i
			continue
		}
		sawCode = true
		var close byte
		switch c {
		case '\'', '"', '`':
			close = c
		case '[':
			close = ']'
		}
		if close != 0 {
			for i++; i < len(q); i++ {
				if q[i] == close {
					// a doubled quote is an escaped one, not the end
					if close != ']' && i+1 < len(q) && q[i+1] == close {
						i++
						continue
					}
					break
				}
			}
		}
	}
	if !sawCode {
		return "", false
	}
	if end >= 0 {
		return q[:end], true
	}
	return q, true
}
