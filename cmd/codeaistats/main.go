// Command codeaistats is the program behind the plugin hooks: "send" runs when a session starts, "show" answers /codeaistats:show.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/regisowsky/codeaistats/internal/report"
)

// server receives the token, so no environment variable or setting can change it; cmd/package -server sets another for development.
var server = "https://codeaistats.reggis.net"

// version is set at build time by cmd/package.
var version = "0.0.0"

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: codeaistats send|show")
		os.Exit(1)
	}
	r := report.Reporter{
		BaseURL:  server,
		Token:    os.Getenv("CLAUDE_PLUGIN_OPTION_TOKEN"),
		Advanced: os.Getenv("CLAUDE_PLUGIN_OPTION_ADVANCED"),
		Dir:      os.Getenv("CLAUDE_PLUGIN_DATA"),
		Version:  version,
		Now:      time.Now,
		HTTP:     report.Client(),
	}
	if r.Dir == "" {
		fmt.Fprintln(os.Stderr, "codeaistats runs from the Claude Code plugin")
		os.Exit(1)
	}
	switch os.Args[1] {
	case "send":
		// Cloud sessions run on short-lived machines, so they are not counted.
		if os.Getenv("CLAUDE_CODE_REMOTE") == "true" {
			return
		}
		if err := r.Daily(context.Background()); err != nil {
			fmt.Fprintln(os.Stderr, "codeaistats:", err)
			os.Exit(1)
		}
	case "show":
		summary, err := r.Send(context.Background())
		// Blocking the prompt shows the result without calling the model.
		message := text(summary, err)
		if err == nil && r.FirstTime() {
			message = welcome(summary)
		}
		_ = json.NewEncoder(os.Stdout).Encode(answer(message))
	default:
		os.Exit(1)
	}
}

func answer(message string) map[string]any {
	return map[string]any{
		"decision": "block", "reason": message,
		"hookSpecificOutput": map[string]any{"hookEventName": "UserPromptExpansion", "suppressOriginalPrompt": true},
	}
}

func text(s report.Summary, err error) string {
	switch {
	case errors.Is(err, report.ErrNoToken):
		return "Add your token first: /plugin configure codeaistats"
	case errors.Is(err, report.ErrUnauthorized):
		return "This token no longer works. Get a new one at " + server
	case errors.Is(err, report.ErrTooOften):
		return "That is enough for today. Your numbers are at " + server
	case err != nil:
		return "The server cannot be reached. Try again in a moment."
	}
	out := "This week: " + totals(s.Week) + "\nThis month: " + totals(s.Month)
	if s.Friends > 0 {
		out += fmt.Sprintf("\nYou are %d of %d among your friends this week.", s.Rank, s.Friends+1)
	}
	return out + scope(s) + "\n" + s.URL
}

// scope is the line that reminds what else was sent.
func scope(s report.Summary) string {
	if !s.Advanced {
		return ""
	}
	return "\nProjects and frequent words are included. Only you can see them."
}

// welcome is the answer to the first /codeaistats:show after connecting.
func welcome(s report.Summary) string {
	return "Connected. Your city is waiting.\n\n" +
		"Every day of work with Claude Code is one building, and the first ones are already standing.\n" +
		"This week: " + totals(s.Week) + scope(s) + "\n\n" +
		"See your city: " + s.URL + "\n\n" +
		"From now on the numbers go out by themselves, once a day. This command sends them right away and shows your week."
}

func totals(t report.Totals) string {
	return fmt.Sprintf("%s tokens, %d h %d min, %d messages", short(t.Tokens), t.Minutes/60, t.Minutes%60, t.Messages)
}

// short writes a count as 1.2B, 34.5M or 6.7k.
func short(n int64) string {
	switch {
	case n >= 1e9:
		return fmt.Sprintf("%.1fB", float64(n)/1e9)
	case n >= 1e6:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1e3:
		return fmt.Sprintf("%.1fk", float64(n)/1e3)
	}
	return fmt.Sprint(n)
}
