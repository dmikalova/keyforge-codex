// Command bpp-issues writes internal/rulings/bpp_issues.json: the number,
// the title and the address of each Bad Penny Press issue, from the
// keyforge-data file bad-penny-press-ask-a-judge.md. The server embeds it,
// so it can title a source that is only the address of an issue. Run it
// with `go generate ./internal/rulings`, from any folder of the module.
//
// With no argument it reads the file of the keyforge-data version in go.mod.
// A test fails when the written file is older than that version.
package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/dmikalova/keyforge-codex/internal/rulings"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "bpp-issues:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	src, err := rulings.BPPSourcePath()
	if err != nil {
		return err
	}

	if len(args) > 0 {
		src = args[0]
	}

	md, err := os.ReadFile(src)
	if err != nil {
		return err
	}

	b, err := rulings.BPPIssuesJSON(string(md))
	if err != nil {
		return err
	}

	out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}").Output()
	if err != nil {
		return fmt.Errorf("find the module: %w", err)
	}

	return os.WriteFile(
		filepath.Join(string(bytes.TrimSpace(out)), "internal", "rulings", rulings.BPPIssuesFile),
		b,
		0o644,
	)
}
