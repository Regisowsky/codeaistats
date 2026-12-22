package transcripts

import (
	"fmt"
	"testing"
	"time"
)

func called(when, reply, call, tool, input string) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":%q,"model":"claude-opus-5-5","content":[{"type":"tool_use","id":%q,"name":%q,"input":%s}],"usage":{}}}`+"\n", when, reply, call, tool, input)
}

func failed(when, call string) string {
	return fmt.Sprintf(`{"type":"user","timestamp":%q,"message":{"content":[{"type":"tool_result","tool_use_id":%q,"is_error":true,"content":"no"}]}}`+"\n", when, call)
}

func priced(when, id string, out int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"id":%q,"model":"claude-opus-5-5","content":[],"usage":{"input_tokens":1000000,"output_tokens":%d}}}`+"\n", when, id, out)
}

func recorded(in, out int, usd float64) string {
	return fmt.Sprintf(`{"type":"cost-state","modelUsage":{"claude-opus-5-5":{"inputTokens":%d,"outputTokens":%d,"costUSD":%g}}}`+"\n", in, out, usd)
}

func utc(t *testing.T) {
	t.Helper()
	local := time.Local
	time.Local = time.UTC
	t.Cleanup(func() { time.Local = local })
}

func TestWork(t *testing.T) {
	utc(t)
	const at = "2026-12-02T10:00:00Z"
	edit := called(at, "r1", "c1", "Edit", `{"old_string":"a\nb\nc","new_string":"b\na\nd\ne"}`)
	cases := []struct {
		name, text              string
		added, removed, commits int
	}{
		{"an edit counts only lines that differ", edit, 2, 1, 0},
		{"the same call twice counts once", edit + edit, 2, 1, 0},
		{"a failed edit changed nothing", edit + failed(at, "c1"), 0, 0, 0},
		{"a new file counts every line", called(at, "r1", "c1", "Write", `{"content":"a\r\n\r\nb\r\n"}`), 3, 0, 0},
		{"a commit inside a longer command", called(at, "r1", "c1", "Bash", `{"command":"cd x && git -C y commit -m z"}`), 0, 0, 1},
		{"a word commit without git", called(at, "r1", "c1", "PowerShell", `{"command":"git log; echo commit"}`), 0, 0, 0},
		{"a foreign tool with other types under the same names", called(at, "r1", "c1", "mcp__x", `{"content":[1],"command":{"a":1}}`), 0, 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			write(t, root, "p/a.jsonl", c.text)
			result, err := Read(root, Options{})
			days := result.Days
			if err != nil || len(days) != 1 {
				t.Fatalf("got days %+v, err %v", days, err)
			}
			if d := days[0]; d.LinesAdded != c.added || d.LinesRemoved != c.removed || d.Commits != c.commits {
				t.Errorf("got +%d -%d and %d commits, want +%d -%d and %d", d.LinesAdded, d.LinesRemoved, d.Commits, c.added, c.removed, c.commits)
			}
		})
	}
}

func TestCost(t *testing.T) {
	utc(t)
	const first, second = "2026-12-02T10:00:00Z", "2026-12-03T10:00:00Z"
	// Opus 5.5: 1M input tokens cost 4 USD, 100K output tokens cost 2 USD.
	cases := []struct {
		name  string
		files map[string]string
		want  map[string]float64
	}{
		{"the price list without a record", map[string]string{"p/a.jsonl": priced(first, "1", 100_000)}, map[string]float64{"2026-12-02": 6}},
		{"the recorded amount splits over the days of the conversation", map[string]string{"p/a.jsonl": priced(first, "1", 0) + priced(second, "2", 0) + recorded(2_000_000, 0, 16)},
			map[string]float64{"2026-12-02": 8, "2026-12-03": 8}},
		{"the highest record wins", map[string]string{"p/a.jsonl": priced(first, "1", 0) + recorded(1_000_000, 0, 5) + recorded(1_000_000, 0, 3)}, map[string]float64{"2026-12-02": 5}},
		{"what the record does not cover goes by the list", map[string]string{"p/a.jsonl": priced(first, "1", 0) + recorded(1_000_000, 0, 5) + priced(second, "2", 0)},
			map[string]float64{"2026-12-02": 4.5, "2026-12-03": 4.5}},
		{"agents belong to the record of their conversation", map[string]string{"p/a.jsonl": priced(first, "1", 0) + recorded(2_000_000, 0, 10), "p/a/subagents/agent-1.jsonl": priced(first, "2", 0)},
			map[string]float64{"2026-12-02": 10}},
		{"a fork does not bring the record of the original again", map[string]string{"p/a.jsonl": priced(first, "1", 0) + recorded(1_000_000, 0, 5), "p/b.jsonl": priced(first, "1", 0) + priced(second, "2", 0) + recorded(2_000_000, 0, 9)},
			map[string]float64{"2026-12-02": 5, "2026-12-03": 4}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			for name, text := range c.files {
				write(t, root, name, text)
			}
			result, err := Read(root, Options{})
			days := result.Days
			if err != nil {
				t.Fatal(err)
			}
			if len(days) != len(c.want) {
				t.Fatalf("got %d days, want %d", len(days), len(c.want))
			}
			for _, d := range days {
				if want := int64(c.want[d.Day] * 1e6); d.CostMicros != want {
					t.Errorf("%s: got cost %d, want %d", d.Day, d.CostMicros, want)
				}
			}
		})
	}
}
