package transcripts

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/regisowsky/codeaistats/internal/project"
)

const maxProjects = 20

// Project holds the totals of one project on one day. The name is the name of a folder, never a path.
type Project struct {
	Day        string `json:"day"`
	Name       string `json:"name"`
	Blocks     int    `json:"blocks"`
	Tokens     int64  `json:"tokens"`
	Commits    int    `json:"commits"`
	CostMicros int64  `json:"cost_micros"`
}

// attribute returns the project of each reply that has one: that of the first file its tool calls name, else the last one known in
// the transcript, else that of its working folder.
func attribute(files []file, places Places) map[string]string {
	names, seen := map[string]string{}, map[string]bool{}
	for _, f := range files {
		last := ""
		for _, id := range f.order {
			t := f.traces[id]
			name := ""
			for _, path := range t.paths {
				if name = places.OfFile(path); name != "" {
					last = name
					break
				}
			}
			if name == "" {
				name = last
			}
			if name == "" {
				name = places.OfDir(t.folder)
			}
			// A forked conversation repeats the reply; the first transcript counts.
			if !seen[id] {
				seen[id] = true
				if name != "" {
					names[id] = name
				}
			}
		}
	}
	// One project is sent under one spelling.
	spelled := map[string]string{}
	for _, name := range names {
		if key := project.Key(name); spelled[key] == "" || name < spelled[key] {
			spelled[key] = name
		}
	}
	for id, name := range names {
		names[id] = spelled[project.Key(name)]
	}
	return names
}

type share struct {
	Project
	blocks map[int64]bool
	usd    float64
}

// projects adds up the replies by day and project, and keeps the projects with the most tokens of each day.
func projects(names map[string]string, files []file, replies map[string]reply, done map[string]work, cost map[string]float64, since string) []Project {
	shares := map[[2]string]*share{}
	of := func(reply string, when time.Time) *share {
		day, name := when.Local().Format(time.DateOnly), names[reply]
		if name == "" || day < since {
			return nil
		}
		key := [2]string{day, name}
		if shares[key] == nil {
			shares[key] = &share{Project: Project{Day: day, Name: name}, blocks: map[int64]bool{}}
		}
		return shares[key]
	}
	for _, f := range files {
		for id, t := range f.traces {
			for _, b := range t.blocks {
				if s := of(id, time.Unix(b*blockSeconds, 0)); s != nil {
					s.blocks[b] = true
				}
			}
		}
	}
	for id, r := range replies {
		if s := of(id, r.when); s != nil {
			s.Tokens += r.in + r.out + r.cacheRead + r.cacheWrite
			s.usd += cost[id]
		}
	}
	for _, w := range done {
		if s := of(w.reply, w.when); s != nil {
			s.Commits += w.commits
		}
	}
	all := make([]Project, 0, len(shares))
	for _, s := range shares {
		s.Blocks, s.CostMicros = len(s.blocks), int64(math.Round(s.usd*1e6))
		all = append(all, s.Project)
	}
	slices.SortFunc(all, func(a, b Project) int {
		return cmp.Or(strings.Compare(a.Day, b.Day), cmp.Compare(b.Tokens, a.Tokens), strings.Compare(a.Name, b.Name))
	})
	perDay := map[string]int{}
	return slices.DeleteFunc(all, func(p Project) bool {
		perDay[p.Day]++
		return perDay[p.Day] > maxProjects
	})
}
