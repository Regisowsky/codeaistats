package transcripts

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// work is the result of one tool call: changed lines or a commit.
type work struct {
	when           time.Time
	added, removed int
	commits        int
	// reply is the ID of the reply that made the call.
	reply string
}

var commit = regexp.MustCompile(`\bgit\b[^|;&\n]*\bcommit\b`)

type block struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Input struct {
		Old      string `json:"old_string"`
		New      string `json:"new_string"`
		Content  string `json:"content"`
		Command  string `json:"command"`
		File     string `json:"file_path"`
		Notebook string `json:"notebook_path"`
	} `json:"input"`
	// Set on tool results.
	Call   string `json:"tool_use_id"`
	Failed bool   `json:"is_error"`
}

func blocksOf(content json.RawMessage) []block {
	var raw []json.RawMessage
	_ = json.Unmarshal(content, &raw)
	var all []block
	for _, one := range raw {
		var b block
		// Third-party tools may use the same field names with other types; skip them.
		if json.Unmarshal(one, &b) == nil {
			all = append(all, b)
		}
	}
	return all
}

func (b block) work(when time.Time) (work, bool) {
	w := work{when: when}
	switch b.Name {
	case "Edit":
		w.added, w.removed = changed(b.Input.Old, b.Input.New)
	case "Write":
		w.added = len(splitLines(b.Input.Content))
	case "Bash", "PowerShell":
		if commit.MatchString(b.Input.Command) {
			w.commits = 1
		}
	}
	return w, w.added+w.removed+w.commits > 0
}

// path returns the file a tool call reads or changes, or "".
func (b block) path() string {
	switch b.Name {
	case "Edit", "Write", "Read":
		return b.Input.File
	case "NotebookEdit":
		return b.Input.Notebook
	}
	return ""
}

// changed counts added and removed lines. Moved lines are not counted.
func changed(before, after string) (added, removed int) {
	count := map[string]int{}
	for _, l := range splitLines(after) {
		count[l]++
	}
	for _, l := range splitLines(before) {
		count[l]--
	}
	for _, n := range count {
		if n > 0 {
			added += n
		} else {
			removed -= n
		}
	}
	return added, removed
}

func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}
