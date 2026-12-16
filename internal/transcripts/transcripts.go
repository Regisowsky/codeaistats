// Package transcripts turns Claude Code transcripts into daily totals. It never returns conversation content.
package transcripts

import (
	"cmp"
	"crypto/sha256"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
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

// Days returns totals for each day starting from since, or for all days if since is empty.
func Days(root, since string) ([]Day, error) {
	paths, err := list(root, since)
	if err != nil {
		return nil, err
	}
	return sum(readAll(root, paths), since), nil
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

func readAll(root string, paths []string) []file {
	files := make([]file, len(paths))
	next := make(chan int)
	var wait sync.WaitGroup
	for range min(8, runtime.NumCPU()) {
		wait.Go(func() {
			for i := range next {
				files[i] = read(root, paths[i])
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

type humanKey struct {
	second int64
	text   [sha256.Size]byte
}

// sum counts each reply and message once, even if a forked conversation repeats it.
func sum(files []file, since string) []Day {
	replies, owner := map[string]reply{}, map[string]string{}
	done, failed := map[string]work{}, map[string]bool{}
	humans := map[humanKey]bool{}
	blocks := map[int64]bool{}
	days := map[string]*Day{}
	sessions := map[string]bool{}
	day := func(when time.Time) *Day {
		name := when.Local().Format(time.DateOnly)
		if name < since {
			return nil
		}
		if days[name] == nil {
			days[name] = &Day{Day: name, Source: Source, Models: map[string]int64{}}
		}
		return days[name]
	}
	for _, f := range files {
		maps.Copy(failed, f.failed)
		for id, w := range f.work {
			if _, known := done[id]; !known {
				done[id] = w
			}
		}
		for id, r := range f.replies {
			if _, known := owner[id]; !known {
				owner[id] = f.session
			}
			old, known := replies[id]
			if known && old.out >= r.out {
				continue
			}
			if known && old.when.Before(r.when) {
				r.when = old.when
			}
			replies[id] = r
		}
		for b := range f.blocks {
			if d := day(time.Unix(b*blockSeconds, 0)); d != nil && !blocks[b] {
				blocks[b] = true
				d.Blocks++
			}
		}
		for _, m := range f.messages {
			key := humanKey{m.when.Unix(), m.text}
			d := day(m.when)
			if d == nil || humans[key] {
				continue
			}
			humans[key] = true
			d.Messages++
			if session := d.Day + " " + f.session; !sessions[session] {
				sessions[session] = true
				d.Sessions++
			}
		}
	}
	cost, extra := settle(files, replies, owner)
	dollars := map[*Day]float64{}
	for id, r := range replies {
		d := day(r.when)
		if d == nil {
			continue
		}
		d.Replies++
		d.TokensIn += r.in
		d.TokensOut += r.out
		d.CacheRead += r.cacheRead
		d.CacheWrite += r.cacheWrite
		d.Models[r.model] += r.out
		dollars[d] += cost[id]
	}
	for _, c := range extra {
		if d := day(c.when); d != nil {
			dollars[d] += c.usd
		}
	}
	for id, w := range done {
		if d := day(w.when); d != nil {
			d.Commits += w.commits
			if !failed[id] {
				d.LinesAdded += w.added
				d.LinesRemoved += w.removed
			}
		}
	}
	for d, usd := range dollars {
		d.CostMicros = int64(math.Round(usd * 1e6))
	}
	result := make([]Day, 0, len(days))
	for _, d := range days {
		d.Models = busiest(d.Models)
		result = append(result, *d)
	}
	slices.SortFunc(result, func(a, b Day) int { return strings.Compare(a.Day, b.Day) })
	return result
}
