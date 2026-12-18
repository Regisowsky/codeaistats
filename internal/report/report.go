// Package report sends daily totals to the server and keeps track of the last delivery.
package report

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/regisowsky/codeaistats/internal/machine"
	"github.com/regisowsky/codeaistats/internal/transcripts"
)

const (
	every    = 20 * time.Hour
	retry    = 10 * time.Minute
	maxReply = 64 << 10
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
}

type state struct {
	Tried   time.Time `json:"tried"`
	Sent    time.Time `json:"sent"`
	LastDay string    `json:"last_day"`
	// Refused is the SHA-256 of a token the server rejected, so it is not retried.
	Refused string  `json:"refused"`
	Summary Summary `json:"summary"`
	// Computer is the identifier this computer is known by.
	Computer string `json:"computer"`
	// Greeted is set once the person has been welcomed after the first delivery.
	Greeted bool `json:"greeted"`
}

// Reporter sends totals to BaseURL. Dir is the plugin data directory provided by Claude Code.
type Reporter struct {
	BaseURL, Token, Dir, Version string
	Now                          func() time.Time
	HTTP                         *http.Client
}

// Client returns an HTTP client that does not follow redirects, so the token is never sent to another host.
func Client() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// Daily sends totals unless a recent delivery or attempt makes it unnecessary.
func (r Reporter) Daily(ctx context.Context) error {
	s := r.load()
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

// Send delivers all days starting from the day of the last delivery.
func (r Reporter) Send(ctx context.Context) (Summary, error) {
	if r.Token == "" {
		return Summary{}, ErrNoToken
	}
	s := r.load()
	s.Tried = r.Now()
	s.Computer = computer(s.Computer)
	if err := r.save(s); err != nil {
		return Summary{}, err
	}
	summary, last, err := r.deliver(ctx, s.LastDay, s.Computer)
	if errors.Is(err, ErrUnauthorized) {
		s.Refused = digest(r.Token)
		return Summary{}, errors.Join(err, r.save(s))
	}
	if err != nil {
		return Summary{}, err
	}
	s.Sent, s.LastDay, s.Refused, s.Summary = r.Now(), last, "", summary
	return summary, r.save(s)
}

func (r Reporter) deliver(ctx context.Context, since, id string) (Summary, string, error) {
	var connection struct {
		Salt string `json:"salt"`
	}
	if err := r.call(ctx, http.MethodGet, "/api/v1/connection", nil, &connection); err != nil {
		return Summary{}, "", err
	}
	root, err := transcripts.Root()
	if err != nil {
		return Summary{}, "", err
	}
	days, err := transcripts.Days(root, since)
	if err != nil {
		return Summary{}, "", err
	}
	now := r.Now()
	days = fit(days, now.Format(time.DateOnly))
	last := since
	if len(days) > 0 {
		last = days[len(days)-1].Day
	}
	_, offset := now.Zone()
	body := map[string]any{"plugin": r.Version, "device": device(connection.Salt, id), "system": runtime.GOOS, "utc_offset": offset / 60, "days": days}
	var summary Summary
	err = r.call(ctx, http.MethodPost, "/api/v1/days", body, &summary)
	return summary, last, err
}

func (r Reporter) call(ctx context.Context, method, path string, body, into any) error {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(r.BaseURL, "/")+path, payload)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+r.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "codeaistats/"+r.Version)
	res, err := r.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(io.LimitReader(res.Body, maxReply)).Decode(into)
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusTooManyRequests:
		return ErrTooOften
	}
	return fmt.Errorf("server answered %d", res.StatusCode)
}

// computer returns the identifier of the system, else the one kept from an earlier delivery, else a new random one.
func computer(kept string) string {
	if id := machine.ID(); id != "" {
		return id
	}
	if kept != "" {
		return kept
	}
	return rand.Text()
}

// device tells the computers of one account apart. Each account of this system has its own transcripts, so it counts as its own.
func device(salt, id string) string {
	home, _ := os.UserHomeDir()
	return digest(salt + "|" + id + "|" + home)
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func (r Reporter) path() string { return filepath.Join(r.Dir, "state.json") }

func (r Reporter) load() state {
	var s state
	if raw, err := os.ReadFile(r.path()); err == nil && json.Unmarshal(raw, &s) != nil {
		return state{}
	}
	return s
}

func (r Reporter) save(s state) error {
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return err
	}
	fresh, err := os.CreateTemp(r.Dir, "state-*.tmp")
	if err != nil {
		return err
	}
	_, err = fresh.Write(raw)
	if err := errors.Join(err, fresh.Close()); err != nil {
		return errors.Join(err, os.Remove(fresh.Name()))
	}
	return os.Rename(fresh.Name(), r.path())
}
