//go:build devsignin

package main

import (
	"errors"
	"flag"
	"log/slog"

	"github.com/dmikalova/login/client/clienttest"

	"github.com/dmikalova/keyforge-codex/internal/server"
)

// This file and devstore.go are in the build of `mage dev` and `mage
// ui:check` only (the tag devsignin). The production binary has no flag and
// no code of the test sign-in.
func init() {
	on := flag.Bool(
		"dev-sign-in", false,
		"serve /dev/sign-in, which signs a test person in, and show sample rulings, "+
			"for local work and the browser checks",
	)

	devSignIn = func(opts *server.Options, log *slog.Logger) error {
		if !*on {
			return nil
		}

		// A real database means real rulings: the fake sign-in must never
		// run against them.
		if opts.Rulings != nil {
			return errors.New("-dev-sign-in refuses to run with a database configured")
		}

		s, err := clienttest.New(clienttest.Config{})
		if err != nil {
			return err
		}

		log.Warn("/dev/sign-in is on: a test person can sign in")

		opts.Auth, opts.DevSignIn = s.Client(), s.Handler()

		// Without a database the review pages answer 503, so a local run
		// shows sample rulings from memory. It is read-only.
		opts.Rulings = newDevRulings()

		return nil
	}
}
