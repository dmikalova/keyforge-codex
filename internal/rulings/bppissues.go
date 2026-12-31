package rulings

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
)

//go:generate go run ../../cmd/bpp-issues

// BPPIssuesFile is the generated list of the Bad Penny Press issues, in
// this folder.
const BPPIssuesFile = "bpp_issues.json"

//go:embed bpp_issues.json
var bppIssuesJSON []byte

// BPPIssue is one Bad Penny Press issue: its number, its title with the
// date, such as "Bad Penny Press: Issue #43 (2023-11-13)", and its address.
type BPPIssue struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url"`
}

// BPPIssuesJSON is the content of BPPIssuesFile for the Markdown of the
// keyforge-data file, the issues in the order of their numbers.
func BPPIssuesJSON(md string) ([]byte, error) {
	var list []BPPIssue

	for n, o := range ParseBPP(md) {
		if o.URL != "" {
			// One heading repeats the name of the newsletter.
			title := strings.Replace(
				o.Title,
				"Bad Penny Press: Bad Penny Press ",
				"Bad Penny Press: ",
				1,
			)
			list = append(list, BPPIssue{Number: n, Title: title, URL: o.URL})
		}
	}

	slices.SortFunc(list, func(a, b BPPIssue) int { return a.Number - b.Number })

	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("write the issues: %w", err)
	}

	return append(b, '\n'), nil
}

// BPPSourcePath is the path of the Bad Penny Press file in the keyforge-data
// module of go.mod.
func BPPSourcePath() (string, error) {
	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}",
		"github.com/dmikalova/keyforge-data").Output()
	if err != nil {
		return "", fmt.Errorf("find keyforge-data: %w", err)
	}

	return filepath.Join(string(bytes.TrimSpace(out)), "sources", "rulings", BPPFile), nil
}

var (
	bppOnce  sync.Once
	bppByKey map[string]string
	bppPath  = regexp.MustCompile(`^/p/issue-(\d+)$`)
)

// AddressKey is the form of an http(s) address that two spellings of the same
// page share: no scheme, no "www.", a lower case host and no trailing slash.
// The bool is false for anything else.
func AddressKey(s string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", false
	}

	return strings.TrimPrefix(strings.ToLower(u.Host), "www.") +
		strings.TrimSuffix(u.EscapedPath(), "/") + "?" + u.RawQuery, true
}

// SameAddress reports whether two http(s) addresses name the same page.
func SameAddress(a, b string) bool {
	ka, ok := AddressKey(a)
	kb, ok2 := AddressKey(b)

	return ok && ok2 && ka == kb
}

// BPPTitle is the title of the Bad Penny Press issue at an address. An
// address of an issue that the list does not have yet, such as
// https://badpennypress.substack.com/p/issue-50, gets "Bad Penny Press:
// Issue #50" without a date. The bool is false for any other address.
func BPPTitle(addr string) (string, bool) {
	bppOnce.Do(func() {
		var list []BPPIssue

		bppByKey = map[string]string{}

		if json.Unmarshal(bppIssuesJSON, &list) != nil {
			return
		}

		for _, i := range list {
			if k, ok := AddressKey(i.URL); ok {
				bppByKey[k] = i.Title
			}
		}
	})

	key, ok := AddressKey(addr)
	if !ok {
		return "", false
	}

	if t, ok := bppByKey[key]; ok {
		return t, true
	}

	u, _ := url.Parse(strings.TrimSpace(addr))
	if strings.TrimPrefix(strings.ToLower(u.Host), "www.") != "badpennypress.substack.com" {
		return "", false
	}

	// A tracking parameter does not change the issue.
	if t, ok := bppByKey[strings.TrimSuffix(key, u.RawQuery)]; ok {
		return t, true
	}

	if m := bppPath.FindStringSubmatch(strings.TrimSuffix(u.EscapedPath(), "/")); m != nil {
		n, _ := strconv.Atoi(m[1])

		return "Bad Penny Press: Issue #" + strconv.Itoa(n), true
	}

	return "", false
}
