package report

import (
	"errors"
	"fmt"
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
	a, b := device("salt-a", "machine-1"), device("salt-b", "machine-1")
	if a == b || len(a) != 64 || strings.Contains(a, "machine") || a != device("salt-a", "machine-1") {
		t.Errorf("device IDs must be stable salted hashes: %s %s", a, b)
	}
}

func TestOneBadDayDoesNotBlockTheDelivery(t *testing.T) {
	r, _, calls := setup(t, http.StatusOK)
	long := "arn:aws:bedrock:us-east-1:123456789012:inference-profile/us.anthropic.claude-sonnet-5-5-v1:0"
	var lines []string
	for i, when := range []string{"2024-01-01T10:00:00Z", "2026-12-15T10:00:00Z", "2031-01-01T10:00:00Z"} {
		lines = append(lines, fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":"%d","model":%q,"content":[],"usage":{"output_tokens":3}}}`, when, i, long))
	}
	writeTranscript(t, strings.Join(lines, "\n")+"\n")
	if _, err := r.Send(t.Context()); err != nil {
		t.Fatal(err)
	}
	sent := (*calls)[len(*calls)-1]
	if strings.Contains(sent, "2024-01-01") || strings.Contains(sent, "2031-01-01") || !strings.Contains(sent, "2026-12-15") {
		t.Errorf("only days the server takes may be sent: %s", sent)
	}
	if !strings.Contains(sent, `"us.anthropic.claude-sonnet-5-5-v1:0":3`) || strings.Contains(sent, "123456789012") {
		t.Errorf("the long model name was not shortened: %s", sent)
	}
	if !strings.Contains(sent, `"utc_offset":0`) {
		t.Errorf("the delivery has no time zone: %s", sent)
	}
}

func TestADayWithManyModelsSendsTheBusiest(t *testing.T) {
	r, _, calls := setup(t, http.StatusOK)
	var lines []string
	for i := 1; i <= 25; i++ {
		lines = append(lines, fmt.Sprintf(`{"type":"assistant","timestamp":"2026-12-15T10:00:00Z","message":{"id":"%d","model":"model-%02d","content":[],"usage":{"output_tokens":%d}}}`, i, i, i))
	}
	writeTranscript(t, strings.Join(lines, "\n")+"\n")
	if _, err := r.Send(t.Context()); err != nil {
		t.Fatal(err)
	}
	sent := (*calls)[len(*calls)-1]
	if got := strings.Count(sent, `"model-`); got != 20 || strings.Contains(sent, `"model-05"`) || !strings.Contains(sent, `"model-06"`) {
		t.Errorf("the server takes at most 20 models a day, got %d: %s", got, sent)
	}
}

func writeTranscript(t *testing.T, text string) {
	t.Helper()
	makeProjects(t)
	dir := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects", "p")
	if err := errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(filepath.Join(dir, "a.jsonl"), []byte(text), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func makeProjects(t *testing.T) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "projects"), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestFirstTimeWelcomesOnce(t *testing.T) {
	r, _, _ := setup(t, 200)
	makeProjects(t)
	if r.FirstTime() {
		t.Fatal("nobody is welcomed before the first delivery")
	}
	if _, err := r.Send(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !r.FirstTime() {
		t.Fatal("the first delivery must be welcomed")
	}
	if r.FirstTime() {
		t.Fatal("the welcome comes only once")
	}
}
