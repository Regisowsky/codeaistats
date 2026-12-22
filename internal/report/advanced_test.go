package report

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/regisowsky/codeaistats/internal/project"
	"github.com/regisowsky/codeaistats/internal/transcripts"
	"github.com/regisowsky/codeaistats/internal/words"
)

// fake is a server whose account can change between sends. It keeps the bodies it accepted or refused.
type fake struct {
	salt, detail, since string
	status, failAt      int
	posts               []string
}

func account(t *testing.T, option, detail string) (Reporter, *fake) {
	t.Helper()
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })
	f := &fake{salt: "salt-of-the-account", detail: detail, since: "2026-12-01T00:00:00Z", status: http.StatusOK}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.WriteHeader(f.status)
			_ = json.NewEncoder(w).Encode(map[string]any{"salt": f.salt, "detail": f.detail, "detail_since": f.since})
			return
		}
		raw, _ := io.ReadAll(r.Body)
		f.posts = append(f.posts, string(raw))
		if len(f.posts) == f.failAt {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, `{"week":{"minutes":5}}`)
	}))
	t.Cleanup(server.Close)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	makeProjects(t)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	return Reporter{BaseURL: server.URL, Token: "t", Dir: t.TempDir(), Version: "1", Advanced: option, Places: project.New(""),
		Now: func() time.Time { return now }, HTTP: Client()}, f
}

// body is one request as the server read it.
type body struct {
	Days     []transcripts.Day     `json:"days"`
	Projects []transcripts.Project `json:"projects"`
	Words    []words.Word          `json:"words"`
	keys     []string
}

func (f *fake) body(t *testing.T, i int) body {
	t.Helper()
	var b body
	var keys map[string]json.RawMessage
	if err := errors.Join(json.Unmarshal([]byte(f.posts[i]), &b), json.Unmarshal([]byte(f.posts[i]), &keys)); err != nil {
		t.Fatal(err)
	}
	b.keys = slices.Sorted(maps.Keys(keys))
	return b
}

func send(t *testing.T, r Reporter, f *fake) body {
	t.Helper()
	if _, err := r.Send(t.Context()); err != nil {
		t.Fatal(err)
	}
	return f.body(t, len(f.posts)-1)
}

func (b body) days() string {
	var names []string
	for _, d := range b.Days {
		names = append(names, d.Day[len("2026-12-"):])
	}
	return strings.Join(names, " ")
}

func line(value map[string]any) string {
	raw, _ := json.Marshal(value)
	// The reader looks for these markers without spaces, as Claude Code writes them.
	return string(raw) + "\n"
}

func say(when, text string) string {
	return line(map[string]any{"type": "user", "timestamp": when, "origin": map[string]any{"kind": "human"}, "message": map[string]any{"content": text}})
}

// reply is one answer of the model in a working folder, which edits the given files.
func reply(when, id, folder string, files ...string) string {
	content := []any{}
	for i, path := range files {
		content = append(content, map[string]any{"type": "tool_use", "id": id + string(rune('a'+i)), "name": "Edit", "input": map[string]any{"file_path": path, "new_string": "x"}})
	}
	return line(map[string]any{"type": "assistant", "timestamp": when, "cwd": folder, "message": map[string]any{
		"id": id, "model": "claude-opus-5-5", "content": content, "usage": map[string]any{"output_tokens": 100}}})
}

// three is a conversation over three days, with words used often enough from the third day on.
func three() string {
	return say("2026-12-10T10:00:00Z", "logowanie logowanie") + reply("2026-12-10T10:00:01Z", "1", "") +
		say("2026-12-11T10:00:00Z", "logowanie ekran") + reply("2026-12-11T10:00:01Z", "2", "") +
		say("2026-12-12T10:00:00Z", "logowanie logowanie ekran") + reply("2026-12-12T10:00:01Z", "3", "")
}

// counting fails the test when projects are looked for.
type counting struct{ t *testing.T }

func (c counting) OfFile(string) string {
	c.t.Error("a project was looked for in the basic scope")
	return ""
}
func (c counting) OfDir(string) string { return c.OfFile("") }

func TestBasicScopeSendsNothingMore(t *testing.T) {
	cases := []struct{ name, option, detail string }{
		{"the option is off and the account wants more", "", "advanced"},
		{"the option is false", "false", "advanced"},
		{"the option is not the exact word", "TRUE", "advanced"},
		{"the account is basic", "true", "basic"},
		{"the server says nothing about the scope", "true", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, f := account(t, c.option, c.detail)
			r.Places = counting{t}
			writeTranscript(t, three()+reply("2026-12-12T11:00:00Z", "4", t.TempDir(), filepath.Join(t.TempDir(), "secret.go")))
			summary, err := r.Send(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			want := []string{"days", "device", "plugin", "system", "utc_offset"}
			if got := f.body(t, 0).keys; !slices.Equal(got, want) || summary.Advanced {
				t.Errorf("got keys %v and advanced %v, want %v", got, summary.Advanced, want)
			}
			if strings.Contains(f.posts[0], "logowanie") || strings.Contains(f.posts[0], "secret") {
				t.Errorf("the delivery carries content: %s", f.posts[0])
			}
			if _, err := os.Stat(filepath.Join(r.Dir, wordsFile)); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("words were kept in the basic scope: %v", err)
			}
		})
	}
}

func TestAdvancedScope(t *testing.T) {
	r, f := account(t, "true", "advanced")
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "sklep", ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	secret := "sk-ant-api03-Abc hasloTajne99 ann@example.com https://example.com/klucz C:\\Users\\ann\\plik zielonyKlucz"
	var text string
	for _, day := range []string{"10", "11", "12", "13", "14"} {
		text += say("2026-12-"+day+"T10:00:00Z", "przycisk "+secret) +
			reply("2026-12-"+day+"T10:00:01Z", "r"+day, filepath.Join(root, "sklep"), filepath.Join(root, "sklep", "src", "a.go"))
	}
	writeTranscript(t, text)
	summary, err := r.Send(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	sent := f.body(t, 0)
	if want := []words.Word{{Word: "przycisk", Count: 5, Days: 5}}; !slices.Equal(sent.Words, want) || !summary.Advanced {
		t.Errorf("got words %v and advanced %v", sent.Words, summary.Advanced)
	}
	want := transcripts.Project{Day: "2026-12-10", Name: "sklep", Blocks: 1, Tokens: 100, CostMicros: 2000}
	if len(sent.Projects) != 5 || sent.Projects[0] != want {
		t.Errorf("got projects %+v, want five like %+v", sent.Projects, want)
	}
	if strings.Contains(f.posts[0], "src") || strings.Contains(f.posts[0], "a.go") || strings.Contains(f.posts[0], filepath.Base(filepath.Dir(root))) {
		t.Errorf("a path left the computer: %s", f.posts[0])
	}
	for _, name := range []string{stateFile, wordsFile} {
		kept, err := os.ReadFile(filepath.Join(r.Dir, name))
		if err != nil || strings.Contains(string(kept), f.salt) || strings.Contains(string(kept), "sk-ant") || strings.Contains(string(kept), "example") {
			t.Errorf("%s holds what it should not, or is missing: %s %v", name, kept, err)
		}
	}
}

func TestWhenTheWholeHistoryIsRead(t *testing.T) {
	const all, recent = "10 11 12", "12"
	cases := []struct {
		name            string
		basic, advanced string
		change          func(t *testing.T, r *Reporter, f *fake)
	}{
		{"the same account", recent, recent, func(*testing.T, *Reporter, *fake) {}},
		{"another salt", all, all, func(_ *testing.T, _ *Reporter, f *fake) { f.salt = "another" }},
		{"the advanced scope chosen again", recent, all, func(_ *testing.T, _ *Reporter, f *fake) { f.since = "2026-12-15T00:00:00Z" }},
		{"the word counts are gone", recent, all, func(t *testing.T, r *Reporter, _ *fake) { _ = os.Remove(filepath.Join(r.Dir, wordsFile)) }},
		{"a state that never recorded the salt", all, all, func(t *testing.T, r *Reporter, _ *fake) {
			raw := `{"tried":"2026-12-15T10:00:00Z","sent":"2026-12-15T10:00:00Z","last_day":"2026-12-12","refused":"","computer":"c","greeted":true}`
			if err := os.WriteFile(filepath.Join(r.Dir, stateFile), []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, c := range cases {
		for _, scope := range []string{"basic", "advanced"} {
			t.Run(c.name+" in the "+scope+" scope", func(t *testing.T) {
				r, f := account(t, "true", scope)
				writeTranscript(t, three())
				first := send(t, r, f)
				c.change(t, &r, f)
				want := c.basic
				if scope == "advanced" {
					want = c.advanced
				}
				second := send(t, r, f)
				if second.days() != want {
					t.Errorf("got days %q, want %q", second.days(), want)
				}
				if !slices.Equal(second.Words, first.Words) {
					t.Errorf("words changed from %v to %v", first.Words, second.Words)
				}
				if third := send(t, r, f); third.days() != recent || !slices.Equal(third.Words, first.Words) {
					t.Errorf("after the delivery got days %q and words %v", third.days(), third.Words)
				}
			})
		}
	}
}

func TestLeavingTheAdvancedScopeForgetsTheWords(t *testing.T) {
	cases := []struct {
		name   string
		change func(r *Reporter, f *fake)
		act    func(t *testing.T, r Reporter) error
	}{
		{"the option turned off, at a start with nothing to send", func(r *Reporter, _ *fake) { r.Advanced = "false" },
			func(t *testing.T, r Reporter) error { return r.Daily(t.Context()) }},
		{"the account turned basic", func(_ *Reporter, f *fake) { f.detail = "basic" },
			func(t *testing.T, r Reporter) error { _, err := r.Send(t.Context()); return err }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, f := account(t, "true", "advanced")
			writeTranscript(t, three())
			send(t, r, f)
			c.change(&r, f)
			if err := c.act(t, r); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(r.Dir, wordsFile)); !errors.Is(err, fs.ErrNotExist) || r.load().DetailSince != "" {
				t.Errorf("kept words (%v) or detail_since %q", err, r.load().DetailSince)
			}
			r.Advanced, f.detail = "true", "advanced"
			if got := send(t, r, f).days(); got != "10 11 12" {
				t.Errorf("turning it on again sent %q, want the whole history", got)
			}
		})
	}
}

func TestTwoRunsCountLikeOne(t *testing.T) {
	later := say("2026-12-12T15:00:00Z", "ekran ekran ekran logowanie") + reply("2026-12-12T15:00:01Z", "4", "") +
		say("2026-12-13T10:00:00Z", "ekran") + reply("2026-12-13T10:00:01Z", "5", "")
	want := []words.Word{{Word: "ekran", Count: 6, Days: 3}, {Word: "logowanie", Count: 6, Days: 3}}

	r, f := account(t, "true", "advanced")
	writeTranscript(t, three())
	if got := send(t, r, f).Words; !slices.Equal(got, []words.Word{{Word: "logowanie", Count: 5, Days: 3}}) {
		t.Fatalf("first run sent %v", got)
	}
	writeTranscript(t, three()+later)
	second := send(t, r, f)
	if second.days() != "12 13" || !slices.Equal(second.Words, want) {
		t.Errorf("second run sent days %q and words %v, want %v", second.days(), second.Words, want)
	}
	if got := send(t, r, f).Words; !slices.Equal(got, want) {
		t.Errorf("a run with nothing new sent %v, want %v", got, want)
	}

	full, g := account(t, "true", "advanced")
	writeTranscript(t, three()+later)
	if got := send(t, full, g).Words; !slices.Equal(got, want) {
		t.Errorf("one full run sent %v, want %v", got, want)
	}
}

func TestLongHistoryGoesInParts(t *testing.T) {
	r, f := account(t, "true", "advanced")
	var text string
	folder := filepath.Join(t.TempDir(), "sklep")
	start := time.Date(2025, 3, 1, 10, 0, 0, 0, time.UTC)
	for i := range 450 {
		day := start.AddDate(0, 0, i).Format(time.RFC3339)
		text += say(day, "przycisk") + reply(day, day, folder)
	}
	writeTranscript(t, text)
	f.failAt = 2
	if _, err := r.Send(t.Context()); err == nil {
		t.Fatal("a failed part did not fail the delivery")
	}
	if s := r.load(); s.LastDay != "" || s.DetailSince != "" || s.SaltDigest != "" || !s.Sent.IsZero() {
		t.Errorf("an unfinished delivery was recorded: %+v", s)
	}
	f.posts, f.failAt = nil, 0
	send(t, r, f)
	var sizes []int
	for i := range f.posts {
		b := f.body(t, i)
		sizes = append(sizes, len(b.Days))
		if len(b.Projects) != len(b.Days) || b.Projects[0].Day != b.Days[0].Day {
			t.Errorf("part %d: %d projects for %d days", i, len(b.Projects), len(b.Days))
		}
		if last := i == len(f.posts)-1; slices.Contains(b.keys, "words") != last {
			t.Errorf("part %d of %d has keys %v", i, len(f.posts), b.keys)
		}
	}
	if !slices.Equal(sizes, []int{200, 200, 50}) || r.load().LastDay != start.AddDate(0, 0, 449).Format(time.DateOnly) {
		t.Errorf("got parts %v and last day %q", sizes, r.load().LastDay)
	}
}

func TestPartsStayUnderTheSizeLimit(t *testing.T) {
	var days []transcripts.Day
	var projects []transcripts.Project
	for i := range 200 {
		day := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i).Format(time.DateOnly)
		days = append(days, transcripts.Day{Day: day, Source: transcripts.Source})
		for j := range 20 {
			// Such characters take six bytes each in JSON.
			projects = append(projects, transcripts.Project{Day: day, Name: strings.Repeat("&", 63) + string(rune('a'+j))})
		}
	}
	parts := split(days, projects)
	sent, total := 0, 0
	for _, p := range parts {
		raw, _ := json.Marshal(map[string]any{"days": p.days, "projects": p.projects})
		if len(raw) > maxRequestBytes {
			t.Errorf("a part takes %d bytes", len(raw))
		}
		sent, total = sent+len(p.days), total+len(p.projects)
	}
	if len(parts) < 2 || sent != len(days) || total != len(projects) {
		t.Errorf("got %d parts with %d days and %d projects", len(parts), sent, total)
	}
}

func TestEmptyDeliveryIsOneRequest(t *testing.T) {
	r, f := account(t, "true", "advanced")
	send(t, r, f)
	for _, want := range []string{`"days":[]`, `"projects":[]`, `"words":[]`} {
		if len(f.posts) != 1 || !strings.Contains(f.posts[0], want) {
			t.Errorf("got requests %v, want one with %s", f.posts, want)
		}
	}
}

func TestRefusedTokenInTheAdvancedScope(t *testing.T) {
	r, f := account(t, "true", "advanced")
	f.status = http.StatusUnauthorized
	writeTranscript(t, three())
	if err := r.Daily(t.Context()); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("got %v, want ErrUnauthorized", err)
	}
	if err := r.Daily(t.Context()); err != nil || r.load().Refused != digest(r.Token) || len(f.posts) != 0 {
		t.Errorf("the refused token was used again: %v, %d deliveries", err, len(f.posts))
	}
}
