package main

import (
	"net/url"
	"strconv"
	"strings"
)

// devAvatar is the avatar of the test people of /dev/sign-in, as login
// gives it in /api/me.
const devAvatar = `{"image":"https://storage.googleapis.com/mklv-keyforge-cards-public/images/cards/callofthearchons/002.webp",` +
	`"style":"width:166.667%;margin-left:-33.333%;margin-top:-22.222%"}`

// devSignIn signs a test person in at /dev/sign-in of the site. The guard
// then answers /api/me of login for that person, so the account check of
// the page agrees with the site.
func (c *checker) devSignIn(name, path string) {
	c.answerMe(stub{status: 200, typ: "application/json", body: []byte(
		`{"user":{"name":` + strconv.Quote(name) + `,"avatar":` + devAvatar + `},` +
			`"urls":{"account":"https://login.` + liveDomain + `/account"},"identities":[]}`,
	)})
	c.open(path)
}

// answerMe sets the answer of the guard to /api/me of login, and to the
// settings that a page of a signed-in reader saves there.
func (c *checker) answerMe(s stub) {
	if c.guard == nil {
		return
	}

	c.guard.mu.Lock()
	c.guard.stubs[meURL] = s
	c.guard.stubs[settingsURL] = stub{status: 204}
	c.guard.mu.Unlock()
}

// signedIn signs the test people in and opens the private pages. The sample
// rulings show, and the roles decide which pages open. It runs after the
// signed-out checks, which need the guard to have no /api/me answer.
func (c *checker) signedIn() {
	if c.guard == nil {
		return
	}

	// A person without a Codex role has no rulings list.
	c.devSignIn("Dev Tester", "/dev/sign-in?next="+url.QueryEscape("/manage/all"))
	got := c.eval(`document.body.innerText.includes('Elusive') ? 'rulings' : 'none'`)
	c.expect("a user without a Codex role sees no rulings list", got == "none", got)
	c.shot("manage-user")

	// The roles person has the Codex roles: the sample rulings show.
	c.devSignIn("Roles Tester", "/dev/sign-in?as=roles&next="+url.QueryEscape("/manage/all"))
	got = c.eval(`document.body.innerText.includes('Elusive') ? 'rulings' : 'none'`)
	c.expect("the roles person sees the sample rulings", got == "rulings", got)
	c.noSideScroll("rulings list")
	c.shot("manage-all")

	for _, p := range []string{"/manage", "/manage/queue", "/manage/settings"} {
		c.open(p)
		got = c.eval(
			`location.pathname + ' ' + (document.querySelector('main') ? 'main' : 'no main')`,
		)
		c.expect("the roles person opens "+p, got == p+" main", got)
		c.shot("signed-in" + strings.ReplaceAll(p, "/", "-"))
	}

	c.devSignIn("Admin Tester", "/dev/sign-in?as=admin&next="+url.QueryEscape("/manage/settings"))
	got = c.eval(`location.pathname`)
	c.expect("the admin opens the settings", got == "/manage/settings", got)
	c.shot("manage-admin")
}
