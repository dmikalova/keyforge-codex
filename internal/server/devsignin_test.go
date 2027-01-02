//go:build devsignin

package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dmikalova/login/client/clienttest"

	"github.com/dmikalova/keyforge-codex/internal/content"
)

// Run with: go test -tags devsignin ./internal/server
func TestDevSignIn(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	s, err := clienttest.New(clienttest.Config{})
	if err != nil {
		t.Fatal(err)
	}

	h := New(Options{
		Content: c, Rulings: fakeRulings{}, Auth: s.Client(), DevSignIn: s.Handler(),
	}).Handler()

	get := func(path string, cookies []*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "http://localhost"+path, http.NoBody)
		r.RemoteAddr = "127.0.0.1:50000"
		for _, ck := range cookies {
			r.AddCookie(ck)
		}

		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		return w
	}

	// The roles person opens the review pages. The others have no Codex
	// role, so the pages turn them away.
	for _, tc := range []struct {
		as   string
		open bool
	}{{"user", false}, {"other", false}, {"admin", false}, {"roles", true}} {
		w := get("/dev/sign-in?as="+tc.as+"&next=//evil.example", nil)
		if w.Header().Get("Location") != "/" || len(w.Result().Cookies()) == 0 {
			t.Fatalf("as=%s: location %q", tc.as, w.Header().Get("Location"))
		}

		for _, path := range []string{"/manage/all", "/manage"} {
			code := get(path, w.Result().Cookies()).Code
			if (code == http.StatusOK) != (tc.open || path == "/manage" && tc.as != "") {
				t.Errorf("as=%s %s: %d", tc.as, path, code)
			}
		}
	}

	// A request from another machine gets no session, even on a loopback Host.
	far := httptest.NewRequest(http.MethodGet, "http://localhost/dev/sign-in?as=roles", http.NoBody)
	fw := httptest.NewRecorder()
	h.ServeHTTP(fw, far)

	if fw.Code != http.StatusNotFound || len(fw.Result().Cookies()) != 0 {
		t.Errorf("a non-loopback RemoteAddr: %d, %d cookies", fw.Code, len(fw.Result().Cookies()))
	}

	r := httptest.NewRequest(http.MethodPost, "http://localhost/dev/sign-in", http.NoBody)
	r.RemoteAddr = "127.0.0.1:50000"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)

	if w.Code == http.StatusFound || w.Code == http.StatusSeeOther {
		t.Errorf("a POST signed in: %d", w.Code)
	}
}
