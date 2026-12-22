package report

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/regisowsky/codeaistats/internal/machine"
)

const maxReply = 64 << 10

// Client returns an HTTP client that does not follow redirects, so the token is never sent to another host.
func Client() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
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
