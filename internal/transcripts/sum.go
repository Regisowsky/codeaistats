package transcripts

import (
	"crypto/sha256"
	"maps"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/regisowsky/codeaistats/internal/words"
)

type humanKey struct {
	second int64
	text   [sha256.Size]byte
}

// sum counts each reply and message once, even if a forked conversation repeats it.
func sum(files []file, o Options) Result {
	since, used := o.Since, words.Daily{}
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
			used.Add(d.Day, m.words)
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
	result := Result{Days: make([]Day, 0, len(days))}
	for _, d := range days {
		d.Models = busiest(d.Models)
		result.Days = append(result.Days, *d)
	}
	slices.SortFunc(result.Days, func(a, b Day) int { return strings.Compare(a.Day, b.Day) })
	if o.Places != nil {
		result.Words = used
		result.Projects = projects(attribute(files, o.Places), files, replies, done, cost, since)
	}
	return result
}
