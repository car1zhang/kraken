package store

import (
	"errors"
	"testing"
)

// periodic_autodone_test.go — schema v43's periodic_jobs.auto_done: the
// column, its two accessors, and the migration from a v42 database.

func autoDoneRow(name string) *PeriodicJob {
	return &PeriodicJob{Name: name, Prefix: name, Template: "t", AtMinute: 540, Enabled: true, ArmedAt: 7, CreatedAt: 7}
}

func TestPeriodicAutoDoneDefaultsOffAndRoundTrips(t *testing.T) {
	s := openTest(t)
	if _, err := s.CreatePeriodicJob(autoDoneRow("triage")); err != nil {
		t.Fatal(err)
	}
	on := autoDoneRow("nightly")
	on.AutoDone = true
	if _, err := s.CreatePeriodicJob(on); err != nil {
		t.Fatal(err)
	}
	triage, err := s.GetPeriodicJob("triage")
	if err != nil || triage.AutoDone {
		t.Fatalf("a row created without the setting: AutoDone = %v, err %v; want false", triage.AutoDone, err)
	}
	nightly, err := s.GetPeriodicJob("nightly")
	if err != nil || !nightly.AutoDone {
		t.Fatalf("a row created with the setting: AutoDone = %v, err %v; want true", nightly.AutoDone, err)
	}
}

func TestSetPeriodicAutoDoneChangesOnlyTheSetting(t *testing.T) {
	s := openTest(t)
	if _, err := s.CreatePeriodicJob(autoDoneRow("triage")); err != nil {
		t.Fatal(err)
	}
	if err := s.StampPeriodicFiring(1, "2026-12-01", "triage-2026-12-01", "note", 99); err != nil {
		t.Fatal(err)
	}
	before, err := s.GetPeriodicJob("triage")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false, false, true} {
		if err := s.SetPeriodicAutoDone("triage", want); err != nil {
			t.Fatalf("SetPeriodicAutoDone(%v): %v", want, err)
		}
		got, err := s.GetPeriodicJob("triage")
		if err != nil {
			t.Fatal(err)
		}
		if got.AutoDone != want {
			t.Fatalf("AutoDone = %v after setting %v", got.AutoDone, want)
		}
		got.AutoDone = before.AutoDone
		if *got != *before {
			t.Fatalf("the setting write moved another column:\n got %+v\nwant %+v", *got, *before)
		}
	}
	if err := s.SetPeriodicAutoDone("ghost", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("SetPeriodicAutoDone on a missing row = %v, want ErrNotFound", err)
	}
}

func TestGetPeriodicJobByID(t *testing.T) {
	s := openTest(t)
	id, err := s.CreatePeriodicJob(autoDoneRow("triage"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.GetPeriodicJobByID(id)
	if err != nil || p.Name != "triage" {
		t.Fatalf("GetPeriodicJobByID(%d) = %+v, %v", id, p, err)
	}
	if err := s.DeletePeriodicJob("triage"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetPeriodicJobByID(id); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a removed row's id = %v, want ErrNotFound", err)
	}
}

// A v42 database has periodic_jobs without the column; v43 adds it, every
// existing row reads off, and a replay over a table that already has it is
// a no-op.
func TestMigrateV42AddsAutoDoneAndKeepsRows(t *testing.T) {
	s := openTest(t)
	if _, err := s.CreatePeriodicJob(autoDoneRow("triage")); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`ALTER TABLE periodic_jobs DROP COLUMN auto_done`); err != nil {
		t.Fatalf("age the table to v42: %v", err)
	}
	if _, err := s.db.Exec(`PRAGMA user_version = 42`); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(); err != nil {
		t.Fatalf("migrate v42 → v43: %v", err)
	}
	p, err := s.GetPeriodicJob("triage")
	if err != nil {
		t.Fatalf("the row did not survive the migration: %v", err)
	}
	if p.AutoDone || p.AtMinute != 540 || !p.Enabled {
		t.Fatalf("migrated row = %+v, want auto-done off and the rest as written", *p)
	}
	if _, err := s.db.Exec(`PRAGMA user_version = 42`); err != nil {
		t.Fatal(err)
	}
	if err := s.migrate(); err != nil {
		t.Fatalf("replaying v43 over a table that has the column: %v", err)
	}
}
