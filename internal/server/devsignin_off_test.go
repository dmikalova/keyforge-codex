package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/dmikalova/keyforge-codex/internal/content"
)

// The build without the tag devsignin has no /dev/sign-in: the site handler
// answers it as any unknown path.
func TestDevSignInIsOffByDefault(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	h := New(Options{Content: c}).Handler()

	for _, as := range []string{"", "?as=admin", "?as=roles&next=/manage"} {
		r := httptest.NewRequest(http.MethodGet, "http://localhost/dev/sign-in"+as, http.NoBody)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)

		if w.Code != http.StatusNotFound || len(w.Result().Cookies()) != 0 {
			t.Errorf("/dev/sign-in%s: %d, %d cookies", as, w.Code, len(w.Result().Cookies()))
		}
	}
}
