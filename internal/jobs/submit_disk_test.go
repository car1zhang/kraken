package jobs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// submit_disk_test.go — SubmitJob's disk rung (diskPreflight).

// The package's other tests submit jobs on whatever machine runs them, so the
// volume probe is stood in for the whole test binary: a developer's nearly
// full disk must not fail tests that have nothing to do with disk. The tests
// below swap it per case.
func init() {
	cellFreeBytes = func(string) (uint64, error) { return 1 << 40, nil }
}

// diskStubFree makes the volume probe answer free/err for one test and
// records the directory it was asked about.
func diskStubFree(t *testing.T, free uint64, err error) *string {
	t.Helper()
	asked := new(string)
	prev := cellFreeBytes
	cellFreeBytes = func(dir string) (uint64, error) {
		*asked = dir
		return free, err
	}
	t.Cleanup(func() { cellFreeBytes = prev })
	return asked
}

func diskStartableJob(t *testing.T) *Job {
	t.Helper()
	edgeSandbox(t)
	edgeFakeRepo(t, "kraken")
	return &Job{Slug: "disk-demo", Repo: "kraken", Body: "# Spec\nreal content\n"}
}

func TestSubmitRefusesBelowTheDiskFloor(t *testing.T) {
	j := diskStartableJob(t)
	rec := edgeStubStartCell(t, nil)
	diskStubFree(t, cellMinFreeBytes-1, nil)

	err := SubmitJob(j)
	if err == nil {
		t.Fatal("SubmitJob below the disk floor = nil, want a refusal")
	}
	for _, want := range []string{"disk-demo", "GB free", "free some space"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q does not contain %q", err, want)
		}
	}
	if rec.calls != 0 {
		t.Fatalf("submitStartCell called %d times on a disk refusal, want 0", rec.calls)
	}
}

func TestSubmitStartsAtTheDiskFloor(t *testing.T) {
	j := diskStartableJob(t)
	rec := edgeStubStartCell(t, nil)
	diskStubFree(t, cellMinFreeBytes, nil)

	if err := SubmitJob(j); err != nil {
		t.Fatalf("SubmitJob with exactly the floor free = %v, want nil", err)
	}
	if rec.calls != 1 {
		t.Fatalf("submitStartCell called %d times, want 1", rec.calls)
	}
}

func TestSubmitDiskProbeFailureNeverRefuses(t *testing.T) {
	j := diskStartableJob(t)
	rec := edgeStubStartCell(t, nil)
	diskStubFree(t, 0, errors.New("statfs: not supported"))

	if err := SubmitJob(j); err != nil {
		t.Fatalf("SubmitJob with an unanswerable disk probe = %v, want nil", err)
	}
	if rec.calls != 1 {
		t.Fatalf("submitStartCell called %d times, want 1", rec.calls)
	}
}

// The cells root does not exist on a fresh install, so the probe must be
// asked about a directory that does.
func TestDiskPreflightAsksAnExistingAncestor(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	asked := diskStubFree(t, cellMinFreeBytes, nil)

	if err := diskPreflight(); err != nil {
		t.Fatalf("diskPreflight = %v, want nil", err)
	}
	if _, err := os.Stat(*asked); err != nil {
		t.Fatalf("probe asked about %q, which does not exist", *asked)
	}
	if rel, err := filepath.Rel(*asked, cellsRoot()); err != nil || strings.HasPrefix(rel, "..") {
		t.Fatalf("probe asked about %q, not an ancestor of %q", *asked, cellsRoot())
	}

	if err := os.MkdirAll(cellsRoot(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := diskPreflight(); err != nil {
		t.Fatalf("diskPreflight = %v, want nil", err)
	}
	if *asked != cellsRoot() {
		t.Fatalf("probe asked about %q with the cells root present, want %q", *asked, cellsRoot())
	}
}

// A disk refusal comes after every job-file refusal, so the reason shown is
// the one that would still be true once the disk had room.
func TestSubmitDiskRefusalComesAfterJobFileRefusals(t *testing.T) {
	j := diskStartableJob(t)
	j.Body = ""
	edgeStubStartCell(t, nil)
	diskStubFree(t, 0, nil)

	err := SubmitJob(j)
	if err == nil || !strings.Contains(err.Error(), "empty spec") {
		t.Fatalf("SubmitJob(empty spec, full disk) = %v, want the empty-spec refusal", err)
	}
}
