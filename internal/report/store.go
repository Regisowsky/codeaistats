package report

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/regisowsky/codeaistats/internal/words"
)

const (
	stateFile = "state.json"
	wordsFile = "words.json"
)

type state struct {
	Tried   time.Time `json:"tried"`
	Sent    time.Time `json:"sent"`
	LastDay string    `json:"last_day"`
	// SaltDigest is the SHA-256 of the account salt of the last full delivery.
	SaltDigest string `json:"salt_digest"`
	// DetailSince is the detail_since of the last full advanced delivery.
	DetailSince string `json:"detail_since,omitempty"`
	// Refused is the SHA-256 of a token the server rejected, so it is not retried.
	Refused string  `json:"refused"`
	Summary Summary `json:"summary"`
	// Computer is the identifier this computer is known by.
	Computer string `json:"computer"`
	// Greeted is set once the person has been welcomed after the first delivery.
	Greeted bool `json:"greeted"`
}

func (r Reporter) load() state {
	var s state
	if raw, err := os.ReadFile(filepath.Join(r.Dir, stateFile)); err == nil && json.Unmarshal(raw, &s) != nil {
		return state{}
	}
	return s
}

func (r Reporter) save(s state) error { return r.write(stateFile, s) }

// loadWords returns the word counts kept on this computer, or false when there are none to read.
func (r Reporter) loadWords() (words.History, bool) {
	var h words.History
	raw, err := os.ReadFile(filepath.Join(r.Dir, wordsFile))
	return h, err == nil && json.Unmarshal(raw, &h) == nil
}

func (r Reporter) saveWords(h words.History) error { return r.write(wordsFile, h) }

// forget removes what only the advanced scope keeps, so turning it on again reads the whole history.
func (r Reporter) forget(s *state) error {
	if err := os.Remove(filepath.Join(r.Dir, wordsFile)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if s.DetailSince == "" {
		return nil
	}
	s.DetailSince = ""
	return r.save(*s)
}

// write replaces a file of the data directory in one step, readable by its owner only.
func (r Reporter) write(name string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(r.Dir, 0o700); err != nil {
		return err
	}
	fresh, err := os.CreateTemp(r.Dir, name+"-*.tmp")
	if err != nil {
		return err
	}
	_, err = fresh.Write(raw)
	if err := errors.Join(err, fresh.Close()); err != nil {
		return errors.Join(err, os.Remove(fresh.Name()))
	}
	return os.Rename(fresh.Name(), filepath.Join(r.Dir, name))
}
