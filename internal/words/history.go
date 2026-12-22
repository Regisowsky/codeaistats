package words

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

const (
	minCount = 5
	minDays  = 3
	most     = 50
	maxKept  = 50_000
)

// Word is one often used word as it is sent.
type Word struct {
	Word  string `json:"word"`
	Count int    `json:"count"`
	Days  int    `json:"days"`
}

// Daily counts words by day.
type Daily map[string]map[string]int

// Add counts the words used on one day.
func (d Daily) Add(day string, used []string) {
	for _, w := range used {
		if d[day] == nil {
			d[day] = map[string]int{}
		}
		d[day][w]++
	}
}

// Total is how often one word was used, and on how many days.
type Total struct {
	Count int `json:"count"`
	Days  int `json:"days"`
}

// History holds the totals of all days before Through. Later days are counted again from the transcripts.
type History struct {
	Through string           `json:"through"`
	Words   map[string]Total `json:"words"`
}

// With returns the totals of the history and of the fresh days it does not hold yet.
func (h History) With(fresh Daily) map[string]Total {
	return h.add(fresh, func(day string) bool { return day >= h.Through })
}

// Until returns the history with the days before the given one added, keeping the most used words within its size.
func (h History) Until(fresh Daily, day string) History {
	day = max(day, h.Through)
	totals := h.add(fresh, func(d string) bool { return d >= h.Through && d < day })
	if len(totals) > maxKept {
		for _, w := range ranked(totals)[maxKept:] {
			delete(totals, w.Word)
		}
	}
	return History{Through: day, Words: totals}
}

func (h History) add(fresh Daily, counts func(day string) bool) map[string]Total {
	totals := maps.Clone(h.Words)
	if totals == nil {
		totals = map[string]Total{}
	}
	for day, used := range fresh {
		if !counts(day) {
			continue
		}
		for w, n := range used {
			t := totals[w]
			totals[w] = Total{t.Count + n, t.Days + 1}
		}
	}
	return totals
}

// Top returns the most used words among those used often enough on enough days.
func Top(totals map[string]Total) []Word {
	often := map[string]Total{}
	for w, t := range totals {
		if t.Count >= minCount && t.Days >= minDays {
			often[w] = t
		}
	}
	all := ranked(often)
	return all[:min(most, len(all))]
}

// ranked sorts by use, and words used equally often by the alphabet.
func ranked(totals map[string]Total) []Word {
	all := make([]Word, 0, len(totals))
	for w, t := range totals {
		all = append(all, Word{w, t.Count, t.Days})
	}
	slices.SortFunc(all, func(a, b Word) int { return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Word, b.Word)) })
	return all
}
