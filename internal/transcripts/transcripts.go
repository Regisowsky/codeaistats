// Package transcripts turns Claude Code transcripts into daily totals and, in the advanced scope, totals per project and counts of
// single words. It never returns messages.
package transcripts

import (
	"cmp"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/regisowsky/codeaistats/internal/words"
)

// Source identifies the tool the totals come from.
const Source = "claude_code"

const (
	blockSeconds = 300
	maxModels    = 20
)

// Day holds the totals for one day in the local time zone.
type Day struct {
	Day          string           `json:"day"`
	Source       string           `json:"source"`
	Sessions     int              `json:"sessions"`
	Messages     int              `json:"messages"`
	Replies      int              `json:"replies"`
	Blocks       int              `json:"blocks"`
	TokensIn     int64            `json:"tokens_in"`
	TokensOut    int64            `json:"tokens_out"`
	CacheRead    int64            `json:"cache_read"`
	CacheWrite   int64            `json:"cache_write"`
	LinesAdded   int              `json:"lines_added"`
	LinesRemoved int              `json:"lines_removed"`
	Commits      int              `json:"commits"`
	CostMicros   int64            `json:"cost_micros"`
	Models       map[string]int64 `json:"models,omitempty"`
}

// Root returns the directory where Claude Code keeps transcripts.
func Root() (string, error) {
	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, "projects"), nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".claude", "projects"), err
}

// Places names the project of a file or of a working folder, or returns "".
type Places interface {
	OfFile(path string) string
	OfDir(path string) string
}

// Options choose what Read returns.
type Options struct {
	// Since is the first day returned; empty means all days.
	Since string
	// Places turns on the advanced scope: projects and words are computed only when it is set.
	Places Places
}

// Result holds what was read. Projects and Words are empty outside the advanced scope.
type Result struct {
	Days     []Day
	Projects []Project
	Words    words.Daily
}

// Read returns the totals of the transcripts under root.
func Read(root string, o Options) (Result, error) {
	paths, err := list(root, o.Since)
	if err != nil {
		return Result{}, err
	}
	return sum(readAll(root, paths, o.Places != nil), o), nil
}

// list returns all transcripts of conversations modified since the given day, including their subagents.
func list(root, since string) ([]string, error) {
	var from time.Time
	if since != "" {
		day, err := time.ParseInLocation(time.DateOnly, since, time.Local)
		if err != nil {
			return nil, err
		}
		from = day
	}
	byConversation, fresh := map[string][]string{}, map[string]bool{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == root {
				return err
			}
			return nil
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		session := place(root, path).session
		byConversation[session] = append(byConversation[session], path)
		if info, err := entry.Info(); err == nil && !info.ModTime().Before(from) {
			fresh[session] = true
		}
		return nil
	})
	var paths []string
	for session := range fresh {
		paths = append(paths, byConversation[session]...)
	}
	return paths, err
}

// busiest keeps the most used models, up to the limit accepted by the server.
func busiest(models map[string]int64) map[string]int64 {
	names := slices.SortedFunc(maps.Keys(models), func(a, b string) int {
		return cmp.Or(cmp.Compare(models[b], models[a]), strings.Compare(a, b))
	})
	for _, name := range names[min(maxModels, len(names)):] {
		delete(models, name)
	}
	return models
}

func readAll(root string, paths []string, advanced bool) []file {
	files := make([]file, len(paths))
	next := make(chan int)
	var wait sync.WaitGroup
	for range min(8, runtime.NumCPU()) {
		wait.Go(func() {
			for i := range next {
				files[i] = read(root, paths[i], advanced)
			}
		})
	}
	for i := range paths {
		next <- i
	}
	close(next)
	wait.Wait()
	files = unique(files)
	slices.SortFunc(files, func(a, b file) int {
		if c := a.first.Compare(b.first); c != 0 {
			return c
		}
		return strings.Compare(a.path, b.path)
	})
	return files
}

// unique drops duplicates left when a conversation moves to another project directory, keeping the longer file.
func unique(files []file) []file {
	best := map[string]file{}
	for _, f := range files {
		key := f.path
		if _, rest, ok := strings.Cut(filepath.ToSlash(f.path), "/"); ok {
			key = rest
		}
		if old, ok := best[key]; !ok || f.size > old.size || f.size == old.size && f.path < old.path {
			best[key] = f
		}
	}
	return slices.Collect(maps.Values(best))
}
