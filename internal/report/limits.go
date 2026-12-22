package report

import (
	"strings"
	"unicode"

	"github.com/regisowsky/codeaistats/internal/transcripts"
	"github.com/regisowsky/codeaistats/internal/words"
)

// Limits of the server. It refuses a whole delivery for one day outside them, which would block every later delivery.
const (
	firstDay      = "2025-02-01"
	maxBlocks     = 288
	maxCount      = 1_000_000
	maxTokens     = 100_000_000_000
	maxLines      = 100_000_000
	maxCostMicros = 100_000_000_000
	maxCommits    = 100_000
	maxModelName  = 64
	maxWordDays   = 10_000
)

// fit drops days the server does not take and keeps every number and model name within its limits.
func fit(days []transcripts.Day, today string) []transcripts.Day {
	out := make([]transcripts.Day, 0, len(days))
	for _, d := range days {
		if !taken(d.Day, today) {
			continue
		}
		d.Sessions, d.Messages, d.Replies = within(d.Sessions, maxCount), within(d.Messages, maxCount), within(d.Replies, maxCount)
		d.Blocks, d.Commits = within(d.Blocks, maxBlocks), within(d.Commits, maxCommits)
		d.LinesAdded, d.LinesRemoved = within(d.LinesAdded, maxLines), within(d.LinesRemoved, maxLines)
		d.TokensIn, d.TokensOut = within(d.TokensIn, maxTokens), within(d.TokensOut, maxTokens)
		d.CacheRead, d.CacheWrite = within(d.CacheRead, maxTokens), within(d.CacheWrite, maxTokens)
		d.CostMicros = within(d.CostMicros, maxCostMicros)
		d.Models = named(d.Models)
		out = append(out, d)
	}
	return out
}

// fitProjects applies the limits of days to projects.
func fitProjects(projects []transcripts.Project, today string) []transcripts.Project {
	out := make([]transcripts.Project, 0, len(projects))
	for _, p := range projects {
		if !taken(p.Day, today) {
			continue
		}
		p.Blocks, p.Commits = within(p.Blocks, maxBlocks), within(p.Commits, maxCommits)
		p.Tokens, p.CostMicros = within(p.Tokens, maxTokens), within(p.CostMicros, maxCostMicros)
		out = append(out, p)
	}
	return out
}

// fitDaily drops the words of days the server does not take.
func fitDaily(used words.Daily, today string) words.Daily {
	for day := range used {
		if !taken(day, today) {
			delete(used, day)
		}
	}
	return used
}

func fitWords(often []words.Word) []words.Word {
	for i, w := range often {
		often[i].Count, often[i].Days = within(w.Count, maxCount), within(w.Days, maxWordDays)
	}
	return often
}

func taken(day, today string) bool { return day >= firstDay && day <= today }

func within[T int | int64](n, ceiling T) T { return max(0, min(n, ceiling)) }

// named shortens long model names to their last part, such as the model at the end of an ARN.
func named(models map[string]int64) map[string]int64 {
	if models == nil {
		return nil
	}
	out := make(map[string]int64, len(models))
	for name, n := range models {
		name = strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, name)
		if runes := []rune(name); len(runes) > maxModelName {
			name = name[strings.LastIndex(name, "/")+1:]
			if runes = []rune(name); len(runes) > maxModelName {
				name = string(runes[len(runes)-maxModelName:])
			}
		}
		if name != "" {
			out[name] = within(out[name]+n, maxTokens)
		}
	}
	return out
}
