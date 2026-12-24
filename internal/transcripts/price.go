package transcripts

import (
	"regexp"
	"strings"
)

// rates are in USD per million tokens. Source: https://platform.claude.com/docs/en/about-claude/pricing, 2026-12-24. The 3.x models
// are retired: their input and output prices come from their announcements, their cache prices from the standard multipliers.
type rates struct{ in, write5m, write1h, read, out float64 }

var prices = map[string]rates{
	"fable-5-2":  {8, 10, 16, .20, 40},
	"fable-5-1":  {10, 12.5, 20, .25, 50},
	"fable-5":    {10, 12.5, 20, 1, 50},
	"opus-5-6":   {4, 5, 8, .20, 20},
	"opus-5-5":   {4, 5, 8, .20, 20},
	"opus-5":     {5, 6.25, 10, .50, 25},
	"opus-4-8":   {5, 6.25, 10, .50, 25},
	"opus-4-7":   {5, 6.25, 10, .50, 25},
	"opus-4-6":   {5, 6.25, 10, .50, 25},
	"opus-4-5":   {5, 6.25, 10, .50, 25},
	"opus-4-1":   {15, 18.75, 30, 1.50, 75},
	"opus-4":     {15, 18.75, 30, 1.50, 75},
	"3-opus":     {15, 18.75, 30, 1.50, 75},
	"sonnet-5-6": {2, 2.5, 4, .10, 10},
	"sonnet-5-5": {2, 2.5, 4, .10, 10},
	"sonnet-5":   {2, 2.5, 4, .20, 10},
	"sonnet-4-6": {3, 3.75, 6, .30, 15},
	"sonnet-4-5": {3, 3.75, 6, .30, 15},
	"sonnet-4":   {3, 3.75, 6, .30, 15},
	"3-7-sonnet": {3, 3.75, 6, .30, 15},
	"3-5-sonnet": {3, 3.75, 6, .30, 15},
	"haiku-5-5":  {.10, .125, .20, .01, .50},
	"haiku-4-5":  {1, 1.25, 2, .10, 5},
	"3-5-haiku":  {.80, 1, 1.6, .08, 4},
	"3-haiku":    {.25, .3125, .50, .025, 1.25},
}

// Haiku 5.5 has a higher rate for prompts over 100K tokens. Sonnet 5.5 cache reads cost more before 2026-10-07.
var (
	longHaiku     = rates{.50, .625, 1, .05, 2.5}
	earlierSonnet = rates{2, 2.5, 4, .20, 10}
)

var dated = regexp.MustCompile(`-(\d{8}|latest)$`)

func priceOf(model, day string, prompt int64) (rates, bool) {
	name := dated.ReplaceAllString(strings.TrimPrefix(model, "claude-"), "")
	switch {
	case name == "haiku-5-5" && prompt > 100_000:
		return longHaiku, true
	case name == "sonnet-5-5" && day < "2026-10-07":
		return earlierSonnet, true
	}
	p, ok := prices[name]
	return p, ok
}

// tokens holds usage counters.
type tokens struct{ in, out, cacheRead, cacheWrite, cacheWrite1h int64 }

func (t *tokens) add(o tokens) {
	t.in, t.out, t.cacheRead = t.in+o.in, t.out+o.out, t.cacheRead+o.cacheRead
	t.cacheWrite, t.cacheWrite1h = t.cacheWrite+o.cacheWrite, t.cacheWrite1h+o.cacheWrite1h
}

// listed returns the cost in USD at list prices, or false for an unknown model.
func (t tokens) listed(model, day string) (float64, bool) {
	p, ok := priceOf(model, day, t.in+t.cacheRead+t.cacheWrite)
	if !ok {
		return 0, false
	}
	hour := min(t.cacheWrite1h, t.cacheWrite)
	return (float64(t.in)*p.in + float64(t.cacheWrite-hour)*p.write5m + float64(hour)*p.write1h +
		float64(t.cacheRead)*p.read + float64(t.out)*p.out) / 1e6, true
}

// prompt returns the input cost at list prices, used to compare how much of a conversation a record covers.
func (t tokens) prompt(model string) float64 {
	p, ok := priceOf(model, "9", 0)
	if !ok {
		return 0
	}
	return float64(t.in)*p.in + float64(t.cacheRead)*p.read + float64(t.cacheWrite)*p.write5m
}
