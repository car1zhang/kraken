package api

import (
	"encoding/json"
	"net/http"
	"testing"
)

// periodic_autodone_test.go — /api/periodic's auto-done-on and auto-done-off
// ops, and the `auto_done` key every row carries.

func autoDoneRowOf(t *testing.T, body []byte) periodicAutoDoneRow {
	t.Helper()
	var out struct {
		OK       bool                `json:"ok"`
		Periodic periodicAutoDoneRow `json:"periodic"`
	}
	if err := json.Unmarshal(body, &out); err != nil || !out.OK {
		t.Fatalf("answer %s: ok=%v err=%v", body, out.OK, err)
	}
	return out.Periodic
}

type periodicAutoDoneRow struct {
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	AutoDone bool   `json:"auto_done"`
	Builtin  bool   `json:"builtin"`
}

func TestPeriodicAutoDoneOps(t *testing.T) {
	mux, _ := periodicContractMux(t)
	if rec := periodicContractPOST(t, mux, "add", "triage", "triage", "09:00", "", periodicContractTemplate); rec.Code != http.StatusOK {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	} else if row := autoDoneRowOf(t, rec.Body.Bytes()); row.AutoDone {
		t.Fatal("a new row has auto-done on; the setting is off until it is asked for")
	}

	rec := periodicContractPOST(t, mux, "auto-done-on", "triage", "", "", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("auto-done-on: %d %s", rec.Code, rec.Body)
	}
	assertShape(t, "POST auto-done-on periodic", rec.Body.Bytes(), periodicContractRowAnswerSpec)
	if row := autoDoneRowOf(t, rec.Body.Bytes()); !row.AutoDone || !row.Enabled || row.Name != "triage" {
		t.Fatalf("after auto-done-on: %+v", row)
	}

	// the list carries it, on the dream row too
	var list struct {
		Periodic []periodicAutoDoneRow `json:"periodic"`
	}
	if err := json.Unmarshal(periodicContractGET(t, mux).Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Periodic) != 2 || list.Periodic[0].AutoDone || !list.Periodic[1].AutoDone {
		t.Fatalf("list = %+v, want dream off and triage on", list.Periodic)
	}

	rec = periodicContractPOST(t, mux, "auto-done-off", "triage", "", "", "", "")
	if rec.Code != http.StatusOK || autoDoneRowOf(t, rec.Body.Bytes()).AutoDone {
		t.Fatalf("auto-done-off: %d %s", rec.Code, rec.Body)
	}

	// the dream row takes the setting like any other
	rec = periodicContractPOST(t, mux, "auto-done-on", "dream", "", "", "", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("auto-done-on dream: %d %s", rec.Code, rec.Body)
	}
	if row := autoDoneRowOf(t, rec.Body.Bytes()); !row.AutoDone || !row.Builtin {
		t.Fatalf("dream after auto-done-on: %+v", row)
	}

	if rec := periodicContractPOST(t, mux, "auto-done-on", "ghost", "", "", "", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("auto-done-on for a missing row: %d, want 404", rec.Code)
	}
}

func TestPeriodicAutoDoneRefusedInMirror(t *testing.T) {
	mux, st := periodicContractMux(t)
	if rec := periodicContractPOST(t, mux, "add", "triage", "triage", "09:00", "", periodicContractTemplate); rec.Code != http.StatusOK {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	SetMirrorMode(true)
	if rec := periodicContractPOST(t, mux, "auto-done-on", "triage", "", "", "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("auto-done-on under mirror: %d, want 403", rec.Code)
	}
	if p, err := st.GetPeriodicJob("triage"); err != nil || p.AutoDone {
		t.Fatalf("a mirror serve changed the setting: %+v, %v", p, err)
	}
}
