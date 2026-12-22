// Package report sends the totals to the server and keeps track of what was delivered.
package report

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/regisowsky/codeaistats/internal/transcripts"
)

const (
	every = 20 * time.Hour
	retry = 10 * time.Minute
)

// Errors the user can act on.
var (
	ErrNoToken      = errors.New("no token")
	ErrUnauthorized = errors.New("token refused")
	ErrTooOften     = errors.New("too many requests")
)

// Totals are the sums for one period, as calculated by the server.
type Totals struct {
	Minutes  int   `json:"minutes"`
	Messages int   `json:"messages"`
	Tokens   int64 `json:"tokens"`
}

// Summary is the server response to a delivery.
type Summary struct {
	Week         Totals `json:"week"`
	Month        Totals `json:"month"`
	Rank         int    `json:"rank"`
	Friends      int    `json:"friends"`
	Language     string `json:"language"`
	LatestPlugin string `json:"latest_plugin"`
	URL          string `json:"url"`
	// Advanced is set by Send when projects and words were part of the delivery.
	Advanced bool `json:"-"`
}

// Reporter sends totals to BaseURL. Dir is the plugin data directory provided by Claude Code.
type Reporter struct {
	BaseURL, Token, Dir, Version string
	// Advanced is the value of the plugin option of that name, as Claude Code passes it.
	Advanced string
	// Places names projects in the advanced scope; nil means the folders of this computer.
	Places transcripts.Places
	Now    func() time.Time
	HTTP   *http.Client
}

// Daily sends totals unless a recent delivery or attempt makes it unnecessary.
func (r Reporter) Daily(ctx context.Context) error {
	s := r.load()
	if !opted(r.Advanced) {
		if err := r.forget(&s); err != nil {
			return err
		}
	}
	now := r.Now()
	if r.Token == "" || s.Refused == digest(r.Token) || now.Sub(s.Sent) < every || now.Sub(s.Tried) < retry {
		return nil
	}
	_, err := r.Send(ctx)
	return err
}

// FirstTime reports true once, on the first call after a delivery has worked, so the person is welcomed a single time.
func (r Reporter) FirstTime() bool {
	s := r.load()
	if s.Greeted || s.Sent.IsZero() {
		return false
	}
	s.Greeted = true
	return r.save(s) == nil
}

// Send delivers all days starting from the day of the last delivery, or the whole history when the server does not have it.
func (r Reporter) Send(ctx context.Context) (Summary, error) {
	if r.Token == "" {
		return Summary{}, ErrNoToken
	}
	s := r.load()
	if !opted(r.Advanced) {
		if err := r.forget(&s); err != nil {
			return Summary{}, err
		}
	}
	s.Tried = r.Now()
	s.Computer = computer(s.Computer)
	if err := r.save(s); err != nil {
		return Summary{}, err
	}
	summary, err := r.deliver(ctx, &s)
	if errors.Is(err, ErrUnauthorized) {
		s.Refused = digest(r.Token)
		return Summary{}, errors.Join(err, r.save(s))
	}
	if err != nil {
		return Summary{}, err
	}
	s.Sent, s.Refused, s.Summary = r.Now(), "", summary
	return summary, r.save(s)
}
