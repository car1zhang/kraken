package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// decodeFileCover reads a compacted --file answer back into its items and hint.
func decodeFileCover(t *testing.T, raw []byte) ([]map[string]any, string) {
	t.Helper()
	var resp struct {
		Items []map[string]any `json:"items"`
		Hint  string           `json:"hint"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("compacted answer does not decode: %v\n%s", err, raw)
	}
	return resp.Items, resp.Hint
}

func TestMMCompactFileCoverKeepsAnchoredItemsWhole(t *testing.T) {
	raw := []byte(`{"items":[
		{"id":7,"kind":"reading","title":"read the parser","content":"func parse() {}","scope":"repo","repo":"widgets","dir":"pkg/parse",
		 "anchor":{"repo":"widgets","path":"pkg/parse/parse.go","start_line":3,"end_line":9}},
		{"id":8,"kind":"decision","title":"parsers never panic","content":"a long body","quote":"a long quote","scope":"repo","repo":"widgets","dir":""}
	]}`)
	out := mmCompactFileCover(raw, "pkg/parse/parse.go")
	if !bytes.Contains(out, []byte("kraken mm show <id>")) {
		t.Errorf("the printed hint does not spell the verb as typed: %s", out)
	}
	items, hint := decodeFileCover(t, out)
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	if items[0]["content"] != "func parse() {}" || items[0]["anchor"] == nil {
		t.Errorf("the item anchored in the file lost its text or anchor: %v", items[0])
	}
	covering := items[1]
	for _, dropped := range []string{"content", "quote"} {
		if _, ok := covering[dropped]; ok {
			t.Errorf("a covering item kept %q: %v", dropped, covering)
		}
	}
	want := map[string]any{"id": float64(8), "kind": "decision", "title": "parsers never panic", "scope": "repo", "repo": "widgets", "dir": ""}
	for k, v := range want {
		if covering[k] != v {
			t.Errorf("covering item %s = %v, want %v", k, covering[k], v)
		}
	}
	if len(covering) != len(want) {
		t.Errorf("covering item carries %d keys, want %d: %v", len(covering), len(want), covering)
	}
	if !strings.Contains(hint, "kraken mm show <id>") {
		t.Errorf("hint does not name the verb that prints an item in full: %q", hint)
	}
}

func TestMMCompactFileCoverMatchesTheRepoPathSpelling(t *testing.T) {
	raw := []byte(`{"items":[{"id":3,"title":"t","content":"body","anchor":{"repo":"widgets","path":"a/b.go"}}]}`)
	items, hint := decodeFileCover(t, mmCompactFileCover(raw, "widgets/a/b.go"))
	if items[0]["content"] != "body" {
		t.Errorf("an anchor matched as repo/path was compacted: %v", items[0])
	}
	if hint != "" {
		t.Errorf("hint set although nothing was compacted: %q", hint)
	}
}

// No writer produces this shape today (a code mark carries no repo or dir of
// its own, so the route admits one only through its anchor); the test guards
// the rule should one ever arrive.
func TestMMCompactFileCoverCompactsAnAnchorInAnotherFile(t *testing.T) {
	raw := []byte(`{"items":[{"id":4,"title":"sibling","content":"body","dir":"a","anchor":{"repo":"widgets","path":"a/other.go"}}]}`)
	items, hint := decodeFileCover(t, mmCompactFileCover(raw, "a/b.go"))
	if _, ok := items[0]["content"]; ok {
		t.Errorf("an item anchored in another file kept its body: %v", items[0])
	}
	if hint == "" {
		t.Error("no hint although an item was compacted")
	}
}

func TestMMCompactFileCoverLeavesWhatItCannotDecodeAlone(t *testing.T) {
	for _, raw := range []string{
		`not json`,
		`{"error":"code anchors unreadable"}`,
		`{"items":[42]}`,
		`{"items":[null]}`,
	} {
		if got := string(mmCompactFileCover([]byte(raw), "a.go")); got != raw {
			t.Errorf("answer %q was rewritten to %q", raw, got)
		}
	}
}

func TestMMCompactFileCoverKeepsAnEmptyListAnArray(t *testing.T) {
	got := string(mmCompactFileCover([]byte(`{"items":[]}`), "a.go"))
	if got != `{"items":[]}`+"\n" {
		t.Errorf("empty answer became %q", got)
	}
}
