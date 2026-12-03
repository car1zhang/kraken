package core

import "testing"

func TestMachineTyped(t *testing.T) {
	for _, text := range []string{
		"<command-name>/color</command-name>",
		"  <task-notification>x</task-notification>",
		"Another Claude session sent a message:\n<teammate-message teammate_id=\"athena\">hi</teammate-message>",
		"you stalled (zeus hit an API error). Continue.",
		"[kraken pr-watch — automated notice] checks failed",
		"/compact Keep one sentence",
		"/handoff",
		"/model claude-opus-5-5",
		"kraken: this account's Fable usage ran out",
		"Linear ENG-12 changed: new comment",
	} {
		if !MachineTyped(text) {
			t.Errorf("MachineTyped(%q) = false, want true", text)
		}
	}
	for _, text := range []string{
		"run the pass",
		"also check the other repo",
		"just /handoff to a new cell",
		// a bump glued onto a draft: the operator typed the front of it
		"hold on [kraken pr-watch — automated notice] checks failed",
		"steering from Carl: look again",
		"[Request interrupted by user]",
	} {
		if MachineTyped(text) {
			t.Errorf("MachineTyped(%q) = true, want false", text)
		}
	}
}
