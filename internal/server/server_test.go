package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dmikalova/mklv-ui/feedback"

	"github.com/dmikalova/keyforge-codex/internal/content"
	"github.com/dmikalova/keyforge-codex/internal/web"
)

func newHandler(t *testing.T, fb *feedback.Handler) http.Handler {
	t.Helper()

	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	return New(Options{Content: c, Feedback: fb}).Handler()
}

func get(t *testing.T, h http.Handler, path string) (int, string) {
	t.Helper()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))

	b, _ := io.ReadAll(rec.Body)

	return rec.Code, string(b)
}

func TestRoutes(t *testing.T) {
	h := newHandler(t, nil)

	cases := []struct {
		path string
		code int
		want string
	}{
		{"/", http.StatusOK, `id="elusive"`},
		{"/?q=taunt", http.StatusOK, `value="taunt"`},
		{
			"/",
			http.StatusOK,
			`content="https://codex.keyforge.cards/static/kfui/previews/codex.webp?v=`,
		},
		{"/robots.txt", http.StatusOK, "User-agent"},
		{"/health", http.StatusOK, "ok"},
		{"/favicon.svg", http.StatusOK, "<svg"},
		{"/nope", http.StatusNotFound, "Page not found"},
	}

	for _, c := range cases {
		code, body := get(t, h, c.path)
		if code != c.code {
			t.Errorf("GET %s = %d, want %d", c.path, code, c.code)
		}

		if !strings.Contains(body, c.want) {
			t.Errorf("GET %s has no %q", c.path, c.want)
		}
	}
}

// sender is a feedback sender that keeps the messages.
type sender struct{ sent []feedback.Message }

func (s *sender) Enabled() bool { return true }

func (s *sender) Send(_ context.Context, m feedback.Message) error {
	s.sent = append(s.sent, m)

	return nil
}

// TestFeedback checks that the feedback form, the ask button of the
// glossary and the privacy line show only with a webhook, and that the post
// is 503 without one.
func TestFeedback(t *testing.T) {
	off := newHandler(t, nil)

	for _, p := range []string{"/"} {
		_, body := get(t, off, p)
		for _, s := range []string{`id="mk-feedback"`, `id="ask"`, "Discord"} {
			if strings.Contains(body, s) {
				t.Errorf("GET %s has %q without a webhook", p, s)
			}
		}
	}

	rec := httptest.NewRecorder()
	off.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodPost, "/api/feedback", strings.NewReader(`{}`)),
	)

	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("POST /api/feedback without a webhook = %d, want 503", rec.Code)
	}

	s := &sender{}
	on := newHandler(t, feedback.New(feedback.Config{Site: "codex.keyforge.cards", Sender: s}))

	_, body := get(t, on, "/")
	for _, want := range []string{`id="mk-feedback"`, `id="ask"`} {
		if !strings.Contains(body, want) {
			t.Errorf("GET / has no %q with a webhook", want)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/feedback",
		strings.NewReader(`{"message":"hi","page":"https://codex.keyforge.cards/"}`))
	req.Header.Set("Content-Type", "application/json")

	rec = httptest.NewRecorder()
	on.ServeHTTP(rec, req)

	if rec.Code != http.StatusNoContent || len(s.sent) != 1 {
		t.Errorf("POST /api/feedback = %d, %d sent", rec.Code, len(s.sent))
	}
}

// TestImagesExist checks that every rules image the content links to is a
// static file.
func TestImagesExist(t *testing.T) {
	c, err := content.Load()
	if err != nil {
		t.Fatal(err)
	}

	var all strings.Builder
	for _, e := range c.Entries {
		all.WriteString(string(e.HTML))
	}

	for _, part := range strings.Split(all.String(), `src="/static/`)[1:] {
		name, _, _ := strings.Cut(part, `"`)
		if !web.HasAsset(name) {
			t.Errorf("no static file %s", name)
		}
	}
}

func TestPWAJoinsLandingPage(t *testing.T) {
	h := newHandler(t, nil)

	rec := httptest.NewRecorder()
	h.ServeHTTP(
		rec,
		httptest.NewRequest(http.MethodGet, "/.well-known/web-app-origin-association", http.NoBody),
	)

	if rec.Code != http.StatusOK {
		t.Fatalf("association status = %d, want 200", rec.Code)
	}

	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("association Content-Type = %q, want JSON", ct)
	}

	if c := rec.Header().Get("Set-Cookie"); c != "" {
		t.Errorf("association sets a cookie: %q", c)
	}

	const want = `{"https://keyforge.cards/":{"scope":"/"}}`
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Errorf("association = %s, want %s", got, want)
	}

	if code, _ := get(t, h, "/manifest.webmanifest"); code != http.StatusNotFound {
		t.Errorf("/manifest.webmanifest status = %d, want 404", code)
	}
}
