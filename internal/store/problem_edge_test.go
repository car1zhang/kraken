package store

// problem_edge_test.go — athena-edge's blind suite for slice "problem" of
// 50-contract.md (simplify-harness): the store half. Written from the
// contract text alone; the working tree's problems.go and schema.go were
// never opened. Dimension: EDGES (the rune cap at and past the limit, empty
// and whitespace text, refusals storing nothing, the since boundary, exact
// slug matching, ties, no foreign key). Happy paths are athena-logic's.

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func edgeProblemStore(t *testing.T) *Store {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	s, err := Open(filepath.Join(t.TempDir(), "kraken.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func edgeProblemAll(t *testing.T, s *Store) []Problem {
	t.Helper()
	rows, err := s.ListProblems(0, "")
	if err != nil {
		t.Fatalf("ListProblems(0, \"\"): %v", err)
	}
	return rows
}

func edgeProblemAdd(t *testing.T, s *Store, p Problem) int64 {
	t.Helper()
	id, err := s.AddProblem(p)
	if err != nil {
		t.Fatalf("AddProblem(%q): %v", p.Text, err)
	}
	return id
}

// Contract: `const ProblemTextMaxRunes = 4000`.
func TestBlindEdgeProblemMaxRunesConstant(t *testing.T) {
	if ProblemTextMaxRunes != 4000 {
		t.Fatalf("ProblemTextMaxRunes = %d, want 4000", ProblemTextMaxRunes)
	}
}

// Contract: "The cap is counted in runes." A text of exactly the cap in
// multi-byte runes (twice the cap in bytes) is accepted and stored whole.
func TestBlindEdgeProblemTextExactlyAtCapInRunesAccepted(t *testing.T) {
	s := edgeProblemStore(t)
	text := strings.Repeat("é", ProblemTextMaxRunes) // 2 bytes per rune
	id, err := s.AddProblem(Problem{Slug: "cap", SessionID: "s1", Text: text})
	if err != nil {
		t.Fatalf("text of exactly %d runes (%d bytes): err = %v, want nil", ProblemTextMaxRunes, len(text), err)
	}
	if id <= 0 {
		t.Fatalf("id = %d, want > 0", id)
	}
	rows := edgeProblemAll(t, s)
	if len(rows) != 1 || rows[0].Text != text {
		t.Fatalf("stored rows = %d, text intact = %v; want 1 row with the full text", len(rows), len(rows) == 1 && rows[0].Text == text)
	}
}

// Contract: ErrProblemText "when the text is ... longer than the cap", and
// "A refused text stores nothing."
func TestBlindEdgeProblemTextOnePastCapRefused(t *testing.T) {
	s := edgeProblemStore(t)
	text := strings.Repeat("é", ProblemTextMaxRunes+1)
	_, err := s.AddProblem(Problem{Slug: "cap", SessionID: "s1", Text: text})
	if !errors.Is(err, ErrProblemText) {
		t.Fatalf("text of %d runes: err = %v, want ErrProblemText", ProblemTextMaxRunes+1, err)
	}
	if rows := edgeProblemAll(t, s); len(rows) != 0 {
		t.Fatalf("a refused text stored %d rows, want 0", len(rows))
	}
}

// ASCII one past the cap too, so a byte-counting cap and a rune-counting cap
// agree on refusing it.
func TestBlindEdgeProblemTextOnePastCapASCIIRefused(t *testing.T) {
	s := edgeProblemStore(t)
	_, err := s.AddProblem(Problem{Slug: "cap", Text: strings.Repeat("a", ProblemTextMaxRunes+1)})
	if !errors.Is(err, ErrProblemText) {
		t.Fatalf("err = %v, want ErrProblemText", err)
	}
	if rows := edgeProblemAll(t, s); len(rows) != 0 {
		t.Fatalf("stored %d rows, want 0", len(rows))
	}
}

// Contract: ErrProblemText "when the text is empty after trimming".
func TestBlindEdgeProblemEmptyAndWhitespaceTextRefused(t *testing.T) {
	s := edgeProblemStore(t)
	for _, text := range []string{"", " ", "\t", "\n", "  \t\n \r\n  "} {
		_, err := s.AddProblem(Problem{Slug: "blank", SessionID: "s1", Text: text})
		if !errors.Is(err, ErrProblemText) {
			t.Errorf("text %q: err = %v, want ErrProblemText", text, err)
		}
	}
	if rows := edgeProblemAll(t, s); len(rows) != 0 {
		t.Fatalf("refused texts stored %d rows, want 0", len(rows))
	}
}

// Contract: "Trims `Text` before storing."
func TestBlindEdgeProblemTextIsTrimmed(t *testing.T) {
	s := edgeProblemStore(t)
	edgeProblemAdd(t, s, Problem{Slug: "trim", Text: " \n\t the build hung  \n"})
	rows := edgeProblemAll(t, s)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].Text != "the build hung" {
		t.Fatalf("stored text %q, want %q", rows[0].Text, "the build hung")
	}
}

// Contract: "`At == 0` is stamped with the current time in unix millis".
func TestBlindEdgeProblemZeroAtIsStampedNowMillis(t *testing.T) {
	s := edgeProblemStore(t)
	before := time.Now().UnixMilli()
	edgeProblemAdd(t, s, Problem{Slug: "at", Text: "x", At: 0})
	after := time.Now().UnixMilli()
	rows := edgeProblemAll(t, s)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].At < before || rows[0].At > after {
		t.Fatalf("At = %d, want within [%d, %d] (unix millis of the add)", rows[0].At, before, after)
	}
}

// Contract: "a non-zero `At` is kept" — including one far in the past.
func TestBlindEdgeProblemNonZeroAtKept(t *testing.T) {
	s := edgeProblemStore(t)
	edgeProblemAdd(t, s, Problem{Slug: "at", Text: "x", At: 1})
	rows := edgeProblemAll(t, s)
	if len(rows) != 1 || rows[0].At != 1 {
		t.Fatalf("rows = %+v, want one row with At 1", rows)
	}
}

// Contract: ListProblems "Returns rows with `At >= since`": the boundary row
// is in, the row one milli before it is out.
func TestBlindEdgeProblemListSinceBoundaryInclusive(t *testing.T) {
	s := edgeProblemStore(t)
	const since = int64(1_800_000_000_000)
	edgeProblemAdd(t, s, Problem{Slug: "b", Text: "before", At: since - 1})
	edgeProblemAdd(t, s, Problem{Slug: "b", Text: "at", At: since})
	edgeProblemAdd(t, s, Problem{Slug: "b", Text: "after", At: since + 1})
	rows, err := s.ListProblems(since, "")
	if err != nil {
		t.Fatalf("ListProblems: %v", err)
	}
	var texts []string
	for _, r := range rows {
		texts = append(texts, r.Text)
	}
	if strings.Join(texts, ",") != "at,after" {
		t.Fatalf("since=%d returned %v, want [at after]", since, texts)
	}
}

// A since past every row returns none.
func TestBlindEdgeProblemListSinceAfterEveryRowIsEmpty(t *testing.T) {
	s := edgeProblemStore(t)
	edgeProblemAdd(t, s, Problem{Slug: "b", Text: "one", At: 100})
	rows, err := s.ListProblems(101, "")
	if err != nil {
		t.Fatalf("ListProblems: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("rows = %+v, want none", rows)
	}
}

// Contract: "oldest first, ties broken by id ascending". Rows inserted out of
// At order, with equal At values among them.
func TestBlindEdgeProblemListTiesByIDAscending(t *testing.T) {
	s := edgeProblemStore(t)
	idLateA := edgeProblemAdd(t, s, Problem{Slug: "t", Text: "late-a", At: 500})
	idEarly := edgeProblemAdd(t, s, Problem{Slug: "t", Text: "early", At: 100})
	idLateB := edgeProblemAdd(t, s, Problem{Slug: "t", Text: "late-b", At: 500})
	idLateC := edgeProblemAdd(t, s, Problem{Slug: "t", Text: "late-c", At: 500})
	rows := edgeProblemAll(t, s)
	want := []int64{idEarly, idLateA, idLateB, idLateC}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(rows), len(want))
	}
	for i, id := range want {
		if rows[i].ID != id {
			t.Fatalf("row %d id = %d, want %d (order %v)", i, rows[i].ID, id, want)
		}
	}
}

// Contract: "otherwise only rows whose `Slug` equals it exactly": no prefix,
// suffix or case-insensitive match.
func TestBlindEdgeProblemListSlugExactMatchOnly(t *testing.T) {
	s := edgeProblemStore(t)
	for _, slug := range []string{"ab", "abc", "xab", "AB", "ab "} {
		edgeProblemAdd(t, s, Problem{Slug: slug, Text: "from " + slug, At: 10})
	}
	rows, err := s.ListProblems(0, "ab")
	if err != nil {
		t.Fatalf("ListProblems: %v", err)
	}
	if len(rows) != 1 || rows[0].Slug != "ab" {
		t.Fatalf("slug \"ab\" returned %+v, want exactly the one row with slug \"ab\"", rows)
	}
	rows, err = s.ListProblems(0, "nope")
	if err != nil {
		t.Fatalf("ListProblems(nope): %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("an unknown slug returned %d rows, want 0", len(rows))
	}
}

// Contract: "`slug == \"\"` returns every job's rows", including a row
// stored with an empty slug of its own.
func TestBlindEdgeProblemListEmptySlugReturnsAll(t *testing.T) {
	s := edgeProblemStore(t)
	edgeProblemAdd(t, s, Problem{Slug: "", Text: "jobless", At: 1})
	edgeProblemAdd(t, s, Problem{Slug: "a", Text: "a", At: 2})
	edgeProblemAdd(t, s, Problem{Slug: "b", Text: "b", At: 3})
	if rows := edgeProblemAll(t, s); len(rows) != 3 {
		t.Fatalf("rows = %d, want 3", len(rows))
	}
}

// Contract: AddProblem "Touches no `jobs` row." A problem naming a real job
// leaves its rev and updated_at where they were.
func TestBlindEdgeProblemAddTouchesNoJobRow(t *testing.T) {
	s := edgeProblemStore(t)
	jobID, err := s.CreateJob(&Job{Slug: "touchy", State: "working", CreatedAt: 1000, UpdatedAt: 2000})
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	before, err := s.GetJobByID(jobID)
	if err != nil {
		t.Fatalf("GetJobByID: %v", err)
	}
	edgeProblemAdd(t, s, Problem{JobID: jobID, Slug: "touchy", SessionID: "sess", Text: "the hook timed out"})
	after, err := s.GetJobByID(jobID)
	if err != nil {
		t.Fatalf("GetJobByID: %v", err)
	}
	if after.Rev != before.Rev || after.UpdatedAt != before.UpdatedAt || after.State != before.State {
		t.Fatalf("job row moved: rev %d→%d, updated_at %d→%d, state %q→%q",
			before.Rev, after.Rev, before.UpdatedAt, after.UpdatedAt, before.State, after.State)
	}
}

// Contract: "The table has no foreign key to `jobs`".
func TestBlindEdgeProblemTableHasNoForeignKey(t *testing.T) {
	s := edgeProblemStore(t)
	rows, err := s.DB().Query(`PRAGMA foreign_key_list(problems)`)
	if err != nil {
		t.Fatalf("foreign_key_list: %v", err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		n++
	}
	if n != 0 {
		t.Fatalf("problems has %d foreign keys, want 0", n)
	}
}

// Contract: "rows outlive archive and hard delete" — and the row keeps the
// job id it was written with.
func TestBlindEdgeProblemRowsOutliveArchiveAndHardDelete(t *testing.T) {
	s := edgeProblemStore(t)
	jobID, err := s.CreateJob(&Job{Slug: "doomed", State: "working"})
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	pid := edgeProblemAdd(t, s, Problem{JobID: jobID, Slug: "doomed", Text: "x", At: 5})
	if _, err := s.ArchiveJob(jobID); err != nil {
		t.Fatalf("ArchiveJob: %v", err)
	}
	if rows := edgeProblemAll(t, s); len(rows) != 1 || rows[0].ID != pid || rows[0].JobID != jobID {
		t.Fatalf("after archive rows = %+v, want the one row with job_id %d", rows, jobID)
	}
	if err := s.DeleteJob(jobID); err != nil {
		t.Fatalf("DeleteJob: %v", err)
	}
	rows := edgeProblemAll(t, s)
	if len(rows) != 1 || rows[0].ID != pid || rows[0].JobID != jobID || rows[0].Slug != "doomed" {
		t.Fatalf("after hard delete rows = %+v, want the one row intact with job_id %d", rows, jobID)
	}
}

// Contract: a problem naming a job that never existed is still stored
// (no foreign key).
func TestBlindEdgeProblemDanglingJobIDStored(t *testing.T) {
	s := edgeProblemStore(t)
	edgeProblemAdd(t, s, Problem{JobID: 987654, Slug: "ghost", Text: "x"})
	rows := edgeProblemAll(t, s)
	if len(rows) != 1 || rows[0].JobID != 987654 {
		t.Fatalf("rows = %+v, want one row with job_id 987654", rows)
	}
}

// Contract: `schemaVersion == 44`.
func TestBlindEdgeProblemSchemaVersion44(t *testing.T) {
	if schemaVersion != 44 {
		t.Fatalf("schemaVersion = %d, want 44", schemaVersion)
	}
	s := edgeProblemStore(t)
	var v int
	if err := s.DB().QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if v != 44 {
		t.Fatalf("fresh database user_version = %d, want 44", v)
	}
}
