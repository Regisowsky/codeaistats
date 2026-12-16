package report

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T, status int) (Reporter, *time.Time, *[]string) {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	var calls []string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		calls = append(calls, r.Method+" "+r.URL.Path+" "+string(raw))
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"salt":"s","week":{"minutes":5}}`)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	return Reporter{BaseURL: server.URL, Token: "t", Dir: t.TempDir(), Version: "1", Now: func() time.Time { return now }, HTTP: Client()}, &now, &calls
}

func TestDaily(t *testing.T) {
	cases := []struct {
		name   string
		status int
		wait   time.Duration
		calls  int
	}{
		{"a second start the same day is silent", http.StatusOK, 19 * time.Hour, 2},
		{"the next day sends again", http.StatusOK, 21 * time.Hour, 4},
		{"a failure is not repeated at once", http.StatusInternalServerError, time.Minute, 1},
		{"a failure is repeated later", http.StatusInternalServerError, time.Hour, 2},
		{"a refused token is not tried again", http.StatusUnauthorized, 48 * time.Hour, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, now, calls := setup(t, c.status)
			// A successful delivery needs an existing, even if empty, projects directory.
			if c.status == http.StatusOK {
				makeProjects(t)
			}
			_ = r.Daily(t.Context())
			*now = now.Add(c.wait)
			_ = r.Daily(t.Context())
			if len(*calls) != c.calls {
				t.Errorf("got %d requests, want %d: %v", len(*calls), c.calls, *calls)
			}
		})
	}
}

func TestNewTokenAfterRefusal(t *testing.T) {
	r, now, calls := setup(t, http.StatusUnauthorized)
	if err := r.Daily(t.Context()); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("got %v, want ErrUnauthorized", err)
	}
	*now = now.Add(time.Hour)
	r.Token = "new"
	_ = r.Daily(t.Context())
	if len(*calls) != 2 {
		t.Errorf("the new token was not used: %v", *calls)
	}
}

func TestRedirectKeepsToken(t *testing.T) {
	leaked := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { leaked = true }))
	defer other.Close()
	first := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer first.Close()
	r, _, _ := setup(t, http.StatusOK)
	r.BaseURL = first.URL
	if _, err := r.Send(t.Context()); err == nil || leaked {
		t.Errorf("redirect was followed: err %v, second host reached %v", err, leaked)
	}
}

func TestDeviceHidesTheComputer(t *testing.T) {
	a, b := device("salt-a"), device("salt-b")
	if a == b || len(a) != 64 || strings.ContainsAny(a, `\/.`) {
		t.Errorf("device IDs must be salted hashes: %s %s", a, b)
	}
}

func makeProjects(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects"), 0o700); err != nil {
		t.Fatal(err)
	}
}
