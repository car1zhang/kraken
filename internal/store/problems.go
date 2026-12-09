package store

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// problems.go — schema v44's problems table: one row per problem an agent
// reported about the harness itself while it worked (`kraken problem
// "<text>"`), read back by the dream pass as evidence (`kraken problem list`).
//
// A row records which job and session it came from and nothing else, and no
// FK ties it to `jobs`: a report outlives the job's archive and hard delete,
// the same posture as the watch store. Nothing here touches a `jobs` row.
//
// Problem carries JSON tags, unlike most types in this package, because the
// route and the CLI serve it as is.

// Problem is one reported problem. At is unix millis.
type Problem struct {
	ID        int64  `json:"id"`
	JobID     int64  `json:"job_id"`
	Slug      string `json:"slug"`
	SessionID string `json:"session_id"`
	Text      string `json:"text"`
	At        int64  `json:"at"`
}

// ProblemTextMaxRunes caps a problem's text, counted in runes after trimming.
const ProblemTextMaxRunes = 4000

// ErrProblemText is returned by AddProblem for a text that is empty after
// trimming or longer than ProblemTextMaxRunes.
var ErrProblemText = errors.New("store: problem text must be 1 to 4000 characters")

// AddProblem stores p with its text trimmed and returns the new row id. A zero
// At is stamped with the current time; p.ID is ignored.
func (s *Store) AddProblem(p Problem) (int64, error) {
	text := strings.TrimSpace(p.Text)
	if text == "" {
		return 0, fmt.Errorf("%w: text is empty", ErrProblemText)
	}
	if n := utf8.RuneCountInString(text); n > ProblemTextMaxRunes {
		return 0, fmt.Errorf("%w: text is %d characters", ErrProblemText, n)
	}
	at := p.At
	if at == 0 {
		at = time.Now().UnixMilli()
	}
	res, err := s.db.Exec(
		`INSERT INTO problems (job_id, slug, session_id, text, at) VALUES (?, ?, ?, ?, ?)`,
		p.JobID, p.Slug, p.SessionID, text, at,
	)
	if err != nil {
		return 0, fmt.Errorf("add problem: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("add problem: %w", err)
	}
	return id, nil
}

// ListProblems returns the rows with At >= since, oldest first and by id on a
// tie. An empty slug returns every job's rows; otherwise only rows whose slug
// equals it exactly.
func (s *Store) ListProblems(since int64, slug string) ([]Problem, error) {
	q := `SELECT id, job_id, slug, session_id, text, at FROM problems WHERE at >= ?`
	args := []any{since}
	if slug != "" {
		q += ` AND slug = ?`
		args = append(args, slug)
	}
	q += ` ORDER BY at, id`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("list problems: %w", err)
	}
	defer rows.Close()
	out := []Problem{}
	for rows.Next() {
		var p Problem
		if err := rows.Scan(&p.ID, &p.JobID, &p.Slug, &p.SessionID, &p.Text, &p.At); err != nil {
			return nil, fmt.Errorf("list problems: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
