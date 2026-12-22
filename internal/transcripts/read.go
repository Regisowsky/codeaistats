package transcripts

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/regisowsky/codeaistats/internal/words"
)

type reply struct {
	when  time.Time
	model string
	tokens
}

type message struct {
	when time.Time
	text [sha256.Size]byte
	// words are set only in the advanced scope; the message itself is not kept.
	words []string
}

// trace is what tells the project of one reply.
type trace struct {
	folder string
	paths  []string
	blocks []int64
}

type file struct {
	path, session string
	size          int64
	first         time.Time
	replies       map[string]reply
	messages      []message
	blocks        map[int64]bool
	work          map[string]work
	failed        map[string]bool
	spent         map[string]spent
	// Set only in the advanced scope; order lists the replies of traces as they appear.
	advanced bool
	traces   map[string]*trace
	order    []string
}

type line struct {
	Type        string    `json:"type"`
	Timestamp   time.Time `json:"timestamp"`
	IsMeta      bool      `json:"isMeta"`
	IsSidechain bool      `json:"isSidechain"`
	Cwd         string    `json:"cwd"`
	Origin      struct {
		Kind string `json:"kind"`
	} `json:"origin"`
	Message struct {
		ID      string          `json:"id"`
		Model   string          `json:"model"`
		Content json.RawMessage `json:"content"`
		Usage   struct {
			In         int64 `json:"input_tokens"`
			Out        int64 `json:"output_tokens"`
			CacheRead  int64 `json:"cache_read_input_tokens"`
			CacheWrite int64 `json:"cache_creation_input_tokens"`
			Created    struct {
				Hour int64 `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
	} `json:"message"`
	ModelUsage map[string]struct {
		In           int64   `json:"inputTokens"`
		Out          int64   `json:"outputTokens"`
		CacheRead    int64   `json:"cacheReadInputTokens"`
		CacheWrite   int64   `json:"cacheCreationInputTokens"`
		CacheWrite1h int64   `json:"cacheCreationEphemeral1hInputTokens"`
		USD          float64 `json:"costUSD"`
	} `json:"modelUsage"`
}

// Markers checked before parsing: tool results make up most of a transcript, and successful ones are not needed.
var (
	fromModel  = []byte(`"type":"assistant"`)
	fromPerson = []byte(`"kind":"human"`)
	failure    = []byte(`"is_error":true`)
	running    = []byte(`"type":"cost-state"`)
	toolCall   = []byte(`"tool_use"`)
)

// location identifies a transcript: project/session.jsonl, or project/session/... for subagents.
type location struct {
	rel, session string
	nested       bool
}

func place(root, path string) location {
	rel, _ := filepath.Rel(root, path)
	parts := strings.Split(filepath.ToSlash(rel), "/")
	return location{rel, strings.TrimSuffix(parts[min(1, len(parts)-1)], ".jsonl"), len(parts) > 2}
}

// read parses one transcript. Unreadable files count as empty and unknown lines are skipped.
func read(root, path string, advanced bool) file {
	at := place(root, path)
	f := file{path: at.rel, session: at.session, replies: map[string]reply{}, blocks: map[int64]bool{},
		work: map[string]work{}, failed: map[string]bool{}, advanced: advanced, traces: map[string]*trace{}}
	handle, err := os.Open(path)
	if err != nil {
		return f
	}
	defer handle.Close()
	if info, err := handle.Stat(); err == nil {
		f.size = info.Size()
	}
	reader := bufio.NewReaderSize(handle, 1<<20)
	for {
		raw, err := reader.ReadBytes('\n')
		if err != nil {
			// An unterminated last line is still being written.
			return f
		}
		if bytes.Contains(raw, fromModel) || bytes.Contains(raw, fromPerson) || bytes.Contains(raw, failure) || bytes.Contains(raw, running) {
			f.add(raw, at.nested)
		}
	}
}

func (f *file) add(raw []byte, nested bool) {
	var l line
	if json.Unmarshal(raw, &l) != nil {
		return
	}
	if l.Type == "cost-state" {
		f.total(l)
		return
	}
	if l.Timestamp.IsZero() {
		return
	}
	if f.first.IsZero() || l.Timestamp.Before(f.first) {
		f.first = l.Timestamp
	}
	switch l.Type {
	case "assistant":
		if l.Message.Model == "<synthetic>" || l.Message.ID == "" {
			return
		}
		f.blocks[l.Timestamp.Unix()/blockSeconds] = true
		f.calls(l)
		u := l.Message.Usage
		old, known := f.replies[l.Message.ID]
		if known && u.Out < old.out {
			return
		}
		when := l.Timestamp
		if known {
			when = old.when
		}
		f.replies[l.Message.ID] = reply{when, strings.TrimPrefix(l.Message.Model, "claude-"), tokens{u.In, u.Out, u.CacheRead, u.CacheWrite, u.Created.Hour}}
	case "user":
		if bytes.Contains(raw, failure) {
			for _, b := range blocksOf(l.Message.Content) {
				if b.Type == "tool_result" && b.Failed {
					f.failed[b.Call] = true
				}
			}
		}
		if nested || l.IsMeta || l.IsSidechain || l.Origin.Kind != "human" {
			return
		}
		text := plain(l.Message.Content)
		if !strings.HasPrefix(text, "[Request interrupted") {
			m := message{when: l.Timestamp, text: sha256.Sum256([]byte(text))}
			if f.advanced {
				m.words = words.Of(text)
			}
			f.messages = append(f.messages, m)
		}
	}
}

// calls records the work of the tool calls on one line of a reply and, in the advanced scope, what tells its project.
func (f *file) calls(l line) {
	id := l.Message.ID
	var t *trace
	if f.advanced {
		if t = f.traces[id]; t == nil {
			t = &trace{folder: l.Cwd}
			f.traces[id], f.order = t, append(f.order, id)
		}
		if b := l.Timestamp.Unix() / blockSeconds; !slices.Contains(t.blocks, b) {
			t.blocks = append(t.blocks, b)
		}
	}
	if !bytes.Contains(l.Message.Content, toolCall) {
		return
	}
	for _, b := range blocksOf(l.Message.Content) {
		if b.Type != "tool_use" {
			continue
		}
		if w, ok := b.work(l.Timestamp); ok {
			w.reply = id
			f.work[b.ID] = w
		}
		if path := b.path(); t != nil && path != "" {
			t.paths = append(t.paths, path)
		}
	}
}

// total keeps the highest recorded total, which covers the whole conversation.
func (f *file) total(l line) {
	fresh, sum, old := map[string]spent{}, 0.0, 0.0
	for model, u := range l.ModelUsage {
		if u.USD > 0 {
			fresh[strings.TrimPrefix(model, "claude-")] = spent{tokens{u.In, u.Out, u.CacheRead, u.CacheWrite, u.CacheWrite1h}, u.USD}
			sum += u.USD
		}
	}
	for _, s := range f.spent {
		old += s.usd
	}
	if sum >= old {
		f.spent = fresh
	}
}

func plain(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(content, &parts)
	var all []string
	for _, p := range parts {
		if p.Type == "text" {
			all = append(all, p.Text)
		}
	}
	return strings.Join(all, "\n")
}
