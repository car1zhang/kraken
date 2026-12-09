package store

// problem_contract_test.go — athena-logic's BLIND tests for 50-contract.md
// (simplify-harness), slice problem: store.Problem, AddProblem, ListProblems
// and schema v44. Written from the contract text alone; the working tree's
// non-test sources were never opened. Dimension: LOGIC (stated invariants and
// happy paths). Refusals (ErrProblemText) belong to athena-edge.

import (
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
)

func contractProblemAdd(t *testing.T, s *Store, p Problem) int64 {
	t.Helper()
	id, err := s.AddProblem(p)
	if err != nil {
		t.Fatalf("AddProblem(%+v): %v", p, err)
	}
	if id <= 0 {
		t.Fatalf("AddProblem returned id %d, want > 0", id)
	}
	return id
}

func contractProblemList(t *testing.T, s *Store, since int64, slug string) []Problem {
	t.Helper()
	rows, err := s.ListProblems(since, slug)
	if err != nil {
		t.Fatalf("ListProblems(%d, %q): %v", since, slug, err)
	}
	return rows
}

// Contract: Problem's JSON keys are id, job_id, slug, session_id, text, at.
func TestBlindLogicProblemJSONKeys(t *testing.T) {
	b, err := json.Marshal(Problem{ID: 1, JobID: 2, Slug: "s", SessionID: "sess", Text: "t", At: 3})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"at", "id", "job_id", "session_id", "slug", "text"}
	if !reflect.DeepEqual(keys, want) {
		t.Fatalf("JSON keys = %v, want %v", keys, want)
	}
	if m["job_id"].(float64) != 2 || m["session_id"].(string) != "sess" || m["at"].(float64) != 3 {
		t.Fatalf("JSON values = %v", m)
	}
}

// Contract: ProblemTextMaxRunes = 4000.
func TestBlindLogicProblemTextMaxRunesIs4000(t *testing.T) {
	if ProblemTextMaxRunes != 4000 {
		t.Fatalf("ProblemTextMaxRunes = %d, want 4000", ProblemTextMaxRunes)
	}
}

// Contract: the cap is counted in runes — 4000 two-byte runes (8000 bytes)
// is at the cap, not over it.
func TestBlindLogicProblemCapCountsRunesNotBytes(t *testing.T) {
	s := openTest(t)
	text := strings.Repeat("é", 4000)
	contractProblemAdd(t, s, Problem{Slug: "rune-job", Text: text, At: 1000})
	rows := contractProblemList(t, s, 0, "rune-job")
	if len(rows) != 1 || rows[0].Text != text {
		t.Fatalf("stored %d rows; want the one 4000-rune text kept whole", len(rows))
	}
}

// Contract: AddProblem trims Text before storing; every other field is kept.
func TestBlindLogicAddProblemTrimsTextAndKeepsFields(t *testing.T) {
	s := openTest(t)
	id := contractProblemAdd(t, s, Problem{JobID: 7, Slug: "trim-job", SessionID: "sess-1", Text: "  \n the hook timed out \t\n", At: 5000})
	rows := contractProblemList(t, s, 0, "")
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	want := Problem{ID: id, JobID: 7, Slug: "trim-job", SessionID: "sess-1", Text: "the hook timed out", At: 5000}
	if rows[0] != want {
		t.Fatalf("row = %+v, want %+v", rows[0], want)
	}
}

// Contract: At == 0 is stamped with the current time in unix millis.
func TestBlindLogicAddProblemStampsZeroAtWithNow(t *testing.T) {
	s := openTest(t)
	before := time.Now().UnixMilli()
	contractProblemAdd(t, s, Problem{Slug: "stamp", Text: "x"})
	after := time.Now().UnixMilli()
	rows := contractProblemList(t, s, 0, "stamp")
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1", len(rows))
	}
	if rows[0].At < before || rows[0].At > after {
		t.Fatalf("At = %d, want unix millis in [%d, %d]", rows[0].At, before, after)
	}
}

// Contract: a non-zero At is kept.
func TestBlindLogicAddProblemKeepsNonZeroAt(t *testing.T) {
	s := openTest(t)
	contractProblemAdd(t, s, Problem{Slug: "kept", Text: "x", At: 123456})
	rows := contractProblemList(t, s, 0, "kept")
	if len(rows) != 1 || rows[0].At != 123456 {
		t.Fatalf("rows = %+v, want one row with At 123456", rows)
	}
}

// Contract: AddProblem returns the new row id; ids are distinct per row and
// ListProblems reports the same id.
func TestBlindLogicAddProblemReturnsTheRowID(t *testing.T) {
	s := openTest(t)
	a := contractProblemAdd(t, s, Problem{Slug: "ids", Text: "a", At: 10})
	b := contractProblemAdd(t, s, Problem{Slug: "ids", Text: "b", At: 20})
	if a == b {
		t.Fatalf("two rows share id %d", a)
	}
	rows := contractProblemList(t, s, 0, "ids")
	if len(rows) != 2 || rows[0].ID != a || rows[1].ID != b {
		t.Fatalf("rows = %+v, want ids %d then %d", rows, a, b)
	}
}

// Contract: AddProblem touches no jobs row.
func TestBlindLogicAddProblemTouchesNoJobRow(t *testing.T) {
	s := openTest(t)
	jid, err := s.CreateJob(&Job{Slug: "untouched", Repo: "kraken", Body: "b", State: "working"})
	if err != nil {
		t.Fatal(err)
	}
	before, err := s.GetJobByID(jid)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Millisecond)
	contractProblemAdd(t, s, Problem{JobID: jid, Slug: "untouched", SessionID: "s", Text: "blocked on a flaky test"})
	after, err := s.GetJobByID(jid)
	if err != nil {
		t.Fatal(err)
	}
	if after.Rev != before.Rev || after.UpdatedAt != before.UpdatedAt || after.State != before.State || after.Body != before.Body {
		t.Fatalf("job row moved: before rev=%d updated=%d, after rev=%d updated=%d", before.Rev, before.UpdatedAt, after.Rev, after.UpdatedAt)
	}
}

// Contract: ListProblems returns rows with At >= since, oldest first, ties
// broken by id ascending.
func TestBlindLogicListProblemsSinceAndOrder(t *testing.T) {
	s := openTest(t)
	// inserted out of time order, with a tie at 300
	idLate := contractProblemAdd(t, s, Problem{Slug: "a", Text: "late", At: 400})
	idTie1 := contractProblemAdd(t, s, Problem{Slug: "b", Text: "tie one", At: 300})
	idOld := contractProblemAdd(t, s, Problem{Slug: "a", Text: "old", At: 100})
	idTie2 := contractProblemAdd(t, s, Problem{Slug: "a", Text: "tie two", At: 300})
	idMid := contractProblemAdd(t, s, Problem{Slug: "c", Text: "mid", At: 200})

	ids := func(rows []Problem) []int64 {
		out := []int64{}
		for _, r := range rows {
			out = append(out, r.ID)
		}
		return out
	}
	if got, want := ids(contractProblemList(t, s, 0, "")), []int64{idOld, idMid, idTie1, idTie2, idLate}; !reflect.DeepEqual(got, want) {
		t.Fatalf("all rows = %v, want %v", got, want)
	}
	// since is inclusive: At >= 200
	if got, want := ids(contractProblemList(t, s, 200, "")), []int64{idMid, idTie1, idTie2, idLate}; !reflect.DeepEqual(got, want) {
		t.Fatalf("since 200 = %v, want %v", got, want)
	}
	if got, want := ids(contractProblemList(t, s, 301, "")), []int64{idLate}; !reflect.DeepEqual(got, want) {
		t.Fatalf("since 301 = %v, want %v", got, want)
	}
}

// Contract: slug == "" returns every job's rows; otherwise only rows whose
// Slug equals it exactly.
func TestBlindLogicListProblemsSlugFilterIsExact(t *testing.T) {
	s := openTest(t)
	a := contractProblemAdd(t, s, Problem{Slug: "fix", Text: "1", At: 1})
	contractProblemAdd(t, s, Problem{Slug: "fix-ui", Text: "2", At: 2})
	contractProblemAdd(t, s, Problem{Slug: "prefix", Text: "3", At: 3})
	contractProblemAdd(t, s, Problem{Slug: "FIX", Text: "4", At: 4})
	d := contractProblemAdd(t, s, Problem{Slug: "fix", Text: "5", At: 5})

	rows := contractProblemList(t, s, 0, "fix")
	if len(rows) != 2 || rows[0].ID != a || rows[1].ID != d {
		t.Fatalf("slug fix = %+v, want exactly ids %d and %d", rows, a, d)
	}
	for _, r := range rows {
		if r.Slug != "fix" {
			t.Fatalf("slug filter returned %q", r.Slug)
		}
	}
	if all := contractProblemList(t, s, 0, ""); len(all) != 5 {
		t.Fatalf("empty slug returned %d rows, want 5", len(all))
	}
}

// Contract: schemaVersion == 44 and a fresh database has the problems table.
func TestBlindLogicProblemFreshSchemaIsV44(t *testing.T) {
	if schemaVersion != 44 {
		t.Fatalf("schemaVersion = %d, want 44", schemaVersion)
	}
	s := openTest(t)
	var version int
	if err := s.DB().QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 44 {
		t.Fatalf("user_version = %d, want 44", version)
	}
	var n int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'problems'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("fresh database has %d problems tables, want 1", n)
	}
}

// Contract: a v43 database ends with the table.
func TestBlindLogicProblemV43MigratesToTable(t *testing.T) {
	s := openTest(t)
	jid, err := s.CreateJob(&Job{Slug: "survivor", Repo: "kraken", Body: "b", State: "blocked"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DROP TABLE problems`); err != nil {
		t.Fatalf("age the database to v43: %v", err)
	}
	if _, err := s.db.Exec(`PRAGMA user_version = 43`); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(); err != nil {
		t.Fatalf("migrate v43 → v44: %v", err)
	}
	var version int
	if err := s.DB().QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 44 {
		t.Fatalf("user_version after migrate = %d, want 44", version)
	}
	contractProblemAdd(t, s, Problem{JobID: jid, Slug: "survivor", Text: "after migrate", At: 9})
	if rows := contractProblemList(t, s, 0, "survivor"); len(rows) != 1 || rows[0].Text != "after migrate" {
		t.Fatalf("rows after migrate = %+v", rows)
	}
	if j, err := s.GetJobByID(jid); err != nil || j.Slug != "survivor" {
		t.Fatalf("existing job lost in migration: %v", err)
	}
}

// Contract: no foreign key to jobs, so rows outlive archive and hard delete.
func TestBlindLogicProblemRowsOutliveArchiveAndDelete(t *testing.T) {
	s := openTest(t)
	jid, err := s.CreateJob(&Job{Slug: "gone", Repo: "kraken", Body: "b", State: "blocked"})
	if err != nil {
		t.Fatal(err)
	}
	id := contractProblemAdd(t, s, Problem{JobID: jid, Slug: "gone", SessionID: "s", Text: "kept forever", At: 50})
	if _, err := s.ArchiveJob(jid); err != nil {
		t.Fatalf("ArchiveJob: %v", err)
	}
	rows := contractProblemList(t, s, 0, "gone")
	if len(rows) != 1 || rows[0].ID != id || rows[0].JobID != jid {
		t.Fatalf("after archive rows = %+v, want the row with job_id %d", rows, jid)
	}
	if err := s.DeleteJob(jid); err != nil {
		t.Fatalf("DeleteJob: %v", err)
	}
	rows = contractProblemList(t, s, 0, "gone")
	if len(rows) != 1 || rows[0].ID != id || rows[0].JobID != jid || rows[0].Text != "kept forever" {
		t.Fatalf("after hard delete rows = %+v, want the row intact with job_id %d", rows, jid)
	}
	var fks int
	if err := s.DB().QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_list('problems')`).Scan(&fks); err != nil {
		t.Fatal(err)
	}
	if fks != 0 {
		t.Fatalf("problems has %d foreign keys, want 0", fks)
	}
}
