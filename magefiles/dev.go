//go:build mage

package main

import (
	"context"
	"os"

	"github.com/dmikalova/project-standards/dev"
	"github.com/magefile/mage/sh"
)

// Dev runs the site at http://localhost:8080 with the test sign-in and three
// sample rulings in memory, so the private pages show content. It builds and
// reloads the site after each change in internal/ or cmd/. Sign in at
// /dev/sign-in?as=user|other|admin|roles&next=/manage.
func Dev(ctx context.Context) error {
	// The test sign-in is in this build only, never in the production one.
	if err := os.Setenv("GOFLAGS", "-tags=devsignin"); err != nil {
		return err
	}

	return dev.Run(ctx, dev.Options{
		Main:     "./cmd/keyforge-codex",
		Args:     []string{"-dev-sign-in"},
		Generate: func() error { return sh.RunV("go", "tool", "templ", "generate", "-path", templDir) },
	})
}
