package transcripts

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// named takes a path of the form repo:name/file and a working folder of the form dir:name.
type named struct{}

func (named) OfFile(path string) string {
	name, _, _ := strings.Cut(path, "/")
	name, found := strings.CutPrefix(name, "repo:")
	if !found {
		return ""
	}
	return name
}

func (named) OfDir(path string) string {
	name, _ := strings.CutPrefix(path, "dir:")
	return name
}

// worked is one line of a reply in a working folder, with one tool call.
func worked(when, id, folder, tool string, input map[string]string, out int) string {
	raw, _ := json.Marshal(input)
	return fmt.Sprintf(`{"type":"assistant","cwd":%q,"timestamp":%q,"message":{"id":%q,"model":"claude-opus-5-5","content":[{"type":"tool_use","id":"%s-%s","name":%q,"input":%s}],"usage":{"output_tokens":%d}}}`+"\n",
		folder, when, id, id, tool, tool, raw, out)
}

func listed(projects []Project) string {
	var all []string
	for _, p := range projects {
		all = append(all, fmt.Sprintf("%s %s b%d t%d c%d $%d", p.Day[len("2026-12-"):], p.Name, p.Blocks, p.Tokens, p.Commits, p.CostMicros))
	}
	return strings.Join(all, "; ")
}

func TestProjects(t *testing.T) {
	utc(t)
	const first, later, next = "2026-12-02T10:00:00Z", "2026-12-02T10:07:00Z", "2026-12-03T10:00:00Z"
	read := func(path string) map[string]string { return map[string]string{"file_path": path} }
	commit := map[string]string{"command": "git commit -m x"}
	start := worked(first, "1", "dir:start", "Bash", commit, 1000)
	edit := worked(first, "2", "dir:start", "Read", read("/nowhere/a"), 0) + worked(first, "2", "dir:start", "Grep", read("repo:ignored/a"), 0) +
		worked(later, "2", "dir:start", "NotebookEdit", map[string]string{"notebook_path": "repo:shop/a.ipynb"}, 2000)
	after := worked(next, "3", "dir:start", "Bash", commit, 3000)

	cases := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"the folder first, then the file, then the last one known", map[string]string{"p/a.jsonl": start + edit + after},
			"02 shop b2 t2000 c0 $40000; 02 start b1 t1000 c1 $20000; 03 shop b1 t3000 c1 $60000"},
		{"a forked conversation counts once", map[string]string{"p/a.jsonl": start + edit, "p/b.jsonl": start + edit + after},
			"02 shop b2 t2000 c0 $40000; 02 start b1 t1000 c1 $20000; 03 shop b1 t3000 c1 $60000"},
		{"an agent knows only its own files", map[string]string{"p/a.jsonl": edit, "p/a/subagents/agent-1.jsonl": start},
			"02 shop b2 t2000 c0 $40000; 02 start b1 t1000 c1 $20000"},
		{"replies with no project are left out", map[string]string{"p/a.jsonl": worked(first, "1", "", "Bash", commit, 5)}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			for name, text := range c.files {
				write(t, root, name, text)
			}
			result, err := Read(root, Options{Places: named{}})
			if err != nil {
				t.Fatal(err)
			}
			if got := listed(result.Projects); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
			if basic, err := Read(root, Options{}); err != nil || basic.Projects != nil || basic.Words != nil {
				t.Errorf("the basic scope got projects or words: %+v %v", basic, err)
			}
		})
	}
}

func TestOnlyTheBusiestProjectsOfADay(t *testing.T) {
	utc(t)
	var text string
	for i := 1; i <= 25; i++ {
		text += worked("2026-12-02T10:00:00Z", fmt.Sprint(i), "", "Edit", map[string]string{"file_path": fmt.Sprintf("repo:p%02d/a", i)}, i)
	}
	root := t.TempDir()
	write(t, root, "p/a.jsonl", text)
	result, err := Read(root, Options{Places: named{}})
	if err != nil {
		t.Fatal(err)
	}
	if p := result.Projects; len(p) != 20 || p[0].Name != "p25" || p[19].Name != "p06" {
		t.Errorf("got %s", listed(p))
	}
}

func TestWordsComeFromThePersonOnce(t *testing.T) {
	utc(t)
	root := t.TempDir()
	message := said("2026-12-02T10:00:00Z", "przycisk przycisk")
	write(t, root, "p/a.jsonl", message+replied("2026-12-02T10:00:01Z", "1", 1))
	write(t, root, "p/b.jsonl", message+said("2026-12-02T11:00:00Z", "ekran"))
	write(t, root, "p/a/subagents/agent-1.jsonl", said("2026-12-02T10:00:00Z", "polecenie"))
	result, err := Read(root, Options{Places: named{}})
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(result.Words); got != "map[2026-12-02:map[ekran:1 przycisk:2]]" {
		t.Errorf("got %s", got)
	}
}
