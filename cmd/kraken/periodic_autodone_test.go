package main

import "testing"

// periodic_autodone_test.go — `k periodic add --auto-done`: the one add flag
// that takes no value.

func TestParsePeriodicAddAutoDone(t *testing.T) {
	for _, args := range [][]string{
		{"triage", "--prefix", "triage", "--at", "09:00", "--auto-done"},
		{"triage", "--auto-done", "--prefix", "triage", "--at", "09:00"},
		{"triage", "--prefix=triage", "--auto-done", "--every", "2h"},
	} {
		a, err := parsePeriodicAdd(args)
		if err != nil || !a.autoDone || a.prefix != "triage" {
			t.Errorf("parsePeriodicAdd(%v) = %+v, %v; want auto-done on and the other flags read", args, a, err)
		}
	}
	a, err := parsePeriodicAdd([]string{"triage", "--prefix", "triage", "--at", "09:00"})
	if err != nil || a.autoDone {
		t.Errorf("without the flag: %+v, %v; want auto-done off", a, err)
	}
	for _, args := range [][]string{
		// it is not a value for the flag before it, and it takes none itself
		{"triage", "--prefix", "--auto-done", "--at", "09:00"},
		{"triage", "--prefix", "triage", "--at", "09:00", "--auto-done=yes"},
		{"triage", "--prefix", "triage", "--at", "09:00", "--auto-done", "yes"},
	} {
		if a, err := parsePeriodicAdd(args); err == nil {
			t.Errorf("parsePeriodicAdd(%v) = %+v, want an error", args, a)
		}
	}
}
