//go:build devsignin

package main

import (
	"flag"
	"log/slog"
	"testing"

	"github.com/dmikalova/keyforge-codex/internal/server"
)

// Run with: go test -tags devsignin ./cmd/keyforge-codex
func TestDevSignInRefusesADatabase(t *testing.T) {
	if err := flag.Set("dev-sign-in", "true"); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = flag.Set("dev-sign-in", "false") })

	// A configured store stands for the real database.
	withDB := server.Options{Rulings: newDevRulings()}
	if err := devSignIn(&withDB, slog.Default()); err == nil || withDB.DevSignIn != nil {
		t.Errorf("a database is configured: err %v, handler %v", err, withDB.DevSignIn)
	}

	var local server.Options
	if err := devSignIn(&local, slog.Default()); err != nil {
		t.Fatal(err)
	}

	if local.DevSignIn == nil || local.Auth == nil || local.Rulings == nil {
		t.Error("without a database the sign-in and the sample rulings are not set")
	}
}
