package transcripts

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func said(when, text string) string {
	return fmt.Sprintf(`{"type":"user","timestamp":%q,"origin":{"kind":"human"},"message":{"content":%q}}`+"\n", when, text)
}

func replied(when, id string, out int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":%q,"model":"claude-opus-5-5","content":[],"usage":{"input_tokens":1,"output_tokens":%d,"cache_read_input_tokens":10,"cache_creation_input_tokens":2}}}`+"\n", when, id, out)
}

func write(t *testing.T, root, name string, parts ...string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(parts, "")), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDays(t *testing.T) {
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })

	const synthetic = `{"type":"assistant","timestamp":"2026-12-02T10:30:00Z","message":{"id":"x","model":"<synthetic>","content":[]}}` + "\n"
	const meta = `{"type":"user","isMeta":true,"timestamp":"2026-12-02T10:00:00Z","origin":{"kind":"human"},"message":{"content":"hidden"}}` + "\n"

	cases := []struct {
		name  string
		files map[string]string
		since string
		want  string
	}{
		{"a streamed reply counts once with its last size", map[string]string{"p/a.jsonl": said("2026-12-02T10:00:00Z", "hi") + replied("2026-12-02T10:00:01Z", "1", 5) + replied("2026-12-02T10:00:02Z", "1", 9)},
			"", "2026-12-02 s1 m1 r1 b1 out9"},
		{"a forked conversation does not repeat the original", map[string]string{
			"p/a.jsonl": said("2026-12-02T10:00:00Z", "hi") + replied("2026-12-02T10:00:01Z", "1", 5),
			"p/b.jsonl": said("2026-12-02T10:00:00Z", "hi") + replied("2026-12-02T10:00:01Z", "1", 5) + said("2026-12-02T11:00:00Z", "more")},
			"", "2026-12-02 s2 m2 r1 b1 out5"},
		{"an agent adds replies but no messages", map[string]string{
			"p/a.jsonl":                   said("2026-12-02T10:00:00Z", "hi"),
			"p/a/subagents/agent-1.jsonl": said("2026-12-02T10:01:00Z", "task") + replied("2026-12-02T10:01:01Z", "2", 7)},
			"", "2026-12-02 s1 m1 r1 b1 out7"},
		{"work past midnight belongs to both days", map[string]string{"p/a.jsonl": replied("2026-12-02T23:59:00Z", "1", 1) + replied("2026-12-03T00:01:00Z", "2", 2)},
			"", "2026-12-02 s0 m0 r1 b1 out1; 2026-12-03 s0 m0 r1 b1 out2"},
		{"days before since are left out", map[string]string{"p/a.jsonl": replied("2026-12-02T10:00:00Z", "1", 1) + replied("2026-12-03T10:00:00Z", "2", 2)},
			"2026-12-03", "2026-12-03 s0 m0 r1 b1 out2"},
		{"unfinished, broken, synthetic and hidden lines are skipped", map[string]string{"p/a.jsonl": "{broken \"type\":\"assistant\"}\n" + synthetic + meta + replied("2026-12-02T10:00:00Z", "1", 3) + strings.TrimSuffix(replied("2026-12-02T12:00:00Z", "2", 4), "\n")},
			"", "2026-12-02 s0 m0 r1 b1 out3"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			for name, text := range c.files {
				write(t, root, name, text)
			}
			result, err := Read(root, Options{Since: c.since})
			days := result.Days
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, d := range days {
				got = append(got, fmt.Sprintf("%s s%d m%d r%d b%d out%d", d.Day, d.Sessions, d.Messages, d.Replies, d.Blocks, d.TokensOut))
			}
			if s := strings.Join(got, "; "); s != c.want {
				t.Errorf("got %q, want %q", s, c.want)
			}
		})
	}
}
