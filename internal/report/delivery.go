package report

import (
	"context"
	"encoding/json"
	"net/http"
	"runtime"
	"time"

	"github.com/regisowsky/codeaistats/internal/project"
	"github.com/regisowsky/codeaistats/internal/transcripts"
	"github.com/regisowsky/codeaistats/internal/words"
)

const (
	maxRequestDays = 200
	// maxRequestBytes leaves room under the 1 MB the server takes for the words and the rest of a request.
	maxRequestBytes = 1<<20 - 32<<10
)

type connection struct {
	Salt        string `json:"salt"`
	Detail      string `json:"detail"`
	DetailSince string `json:"detail_since"`
}

// deliver sends what the server does not have yet, and records in s what was delivered once all of it is.
func (r Reporter) deliver(ctx context.Context, s *state) (Summary, error) {
	var account connection
	if err := r.call(ctx, http.MethodGet, "/api/v1/connection", nil, &account); err != nil {
		return Summary{}, err
	}
	advanced := inForce(r.Advanced, account.Detail)
	if !advanced {
		if err := r.forget(s); err != nil {
			return Summary{}, err
		}
	}
	// A new salt means another account or a server that started empty, so it has none of the history.
	salt := digest(account.Salt)
	full := s.SaltDigest != salt
	var history words.History
	if advanced && !full {
		kept, ok := r.loadWords()
		if full = !ok || s.DetailSince != account.DetailSince; !full {
			history = kept
		}
	}
	options := transcripts.Options{Since: s.LastDay}
	if advanced {
		options.Since = min(s.LastDay, history.Through)
		if options.Places = r.Places; options.Places == nil {
			options.Places = project.System()
		}
	}
	if full {
		options.Since = ""
	}
	root, err := transcripts.Root()
	if err != nil {
		return Summary{}, err
	}
	result, err := transcripts.Read(root, options)
	if err != nil {
		return Summary{}, err
	}
	now := r.Now()
	today := now.Format(time.DateOnly)
	days := fit(result.Days, today)
	last := options.Since
	if len(days) > 0 {
		last = days[len(days)-1].Day
	}
	fresh := fitDaily(result.Words, today)
	_, offset := now.Zone()
	var summary Summary
	parts := split(days, fitProjects(result.Projects, today))
	for i, p := range parts {
		body := map[string]any{"plugin": r.Version, "device": device(account.Salt, s.Computer), "system": runtime.GOOS, "utc_offset": offset / 60, "days": p.days}
		if advanced {
			body["projects"] = p.projects
			if i == len(parts)-1 {
				body["words"] = fitWords(words.Top(history.With(fresh)))
			}
		}
		summary = Summary{}
		if err := r.call(ctx, http.MethodPost, "/api/v1/days", body, &summary); err != nil {
			return Summary{}, err
		}
	}
	if advanced {
		if err := r.saveWords(history.Until(fresh, last)); err != nil {
			return Summary{}, err
		}
		s.DetailSince = account.DetailSince
	}
	s.LastDay, s.SaltDigest = last, salt
	summary.Advanced = advanced
	return summary, nil
}

type part struct {
	days     []transcripts.Day
	projects []transcripts.Project
}

// split cuts a delivery into requests the server takes. Projects go with their day; an empty delivery is one request.
func split(days []transcripts.Day, projects []transcripts.Project) []part {
	byDay := map[string][]transcripts.Project{}
	for _, p := range projects {
		byDay[p.Day] = append(byDay[p.Day], p)
	}
	var parts []part
	start, bytes, with := 0, 0, []transcripts.Project{}
	for i, d := range days {
		n := size(d)
		for _, p := range byDay[d.Day] {
			n += size(p)
		}
		if i > start && (i-start == maxRequestDays || bytes+n > maxRequestBytes) {
			parts = append(parts, part{days[start:i], with})
			start, bytes, with = i, 0, []transcripts.Project{}
		}
		bytes += n
		with = append(with, byDay[d.Day]...)
	}
	return append(parts, part{days[start:], with})
}

// size is the number of bytes a value takes in a request, with its separator.
func size(value any) int {
	raw, _ := json.Marshal(value)
	return len(raw) + 1
}
