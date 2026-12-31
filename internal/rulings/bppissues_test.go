package rulings

import (
	"bytes"
	"os"
	"testing"
)

func TestBPPTitle(t *testing.T) {
	for _, tc := range []struct {
		addr, want string
		ok         bool
	}{
		{
			"https://badpennypress.substack.com/p/issue-7",
			"Bad Penny Press: Issue #7 (2023-03-06)", true,
		},
		{
			"http://www.badpennypress.substack.com/p/issue-7/",
			"Bad Penny Press: Issue #7 (2023-03-06)", true,
		},
		{
			"https://badpennypress.substack.com/p/bad-penny-press-issue-1",
			"Bad Penny Press: Issue #1 (2023-01-24)", true,
		},
		// An issue that the list does not have yet: the number from the address.
		{"https://badpennypress.substack.com/p/issue-9999", "Bad Penny Press: Issue #9999", true},
		{
			"https://badpennypress.substack.com/p/issue-7?utm=x",
			"Bad Penny Press: Issue #7 (2023-03-06)", true,
		},
		{"https://badpennypress.substack.com/p/about", "", false},
		{"https://example.com/p/issue-7", "", false},
		{"Rulebook", "", false},
		{"", "", false},
	} {
		if got, ok := BPPTitle(tc.addr); got != tc.want || ok != tc.ok {
			t.Errorf("BPPTitle(%q) = %q, %v; want %q, %v", tc.addr, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSameAddress(t *testing.T) {
	if !SameAddress("http://www.Example.com/a/", "https://example.com/a") {
		t.Error("the same page with another spelling")
	}

	for _, b := range []string{"https://example.com/b", "https://example.com/a?x=1", "a", ""} {
		if SameAddress("https://example.com/a", b) {
			t.Errorf("%q is not the same page", b)
		}
	}
}

// TestBPPIssuesCurrent fails when keyforge-data has a newer issue file than
// the list in this folder. Run `go generate ./internal/rulings`.
func TestBPPIssuesCurrent(t *testing.T) {
	path, err := BPPSourcePath()
	if err != nil {
		t.Skip(err)
	}

	md, err := os.ReadFile(path)
	if err != nil {
		t.Skip(err)
	}

	want, err := BPPIssuesJSON(string(md))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(want, bppIssuesJSON) {
		t.Errorf("%s is not current: run go generate ./internal/rulings", BPPIssuesFile)
	}
}
