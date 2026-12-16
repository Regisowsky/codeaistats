# CodeAiStats

A Claude Code plugin that turns your year of AI coding into a city, where every day of work is a building. You get a public or friends-only page, a card for your GitHub README and a weekly comparison with friends.

Unofficial, not affiliated with Anthropic.

> **Status:** in development. The service is not open yet and there is no release to install.

## How it works

When a Claude Code session starts, the plugin reads the transcripts stored on your computer, adds them up by day and sends the totals to your account. It does this in the background, at most once every 20 hours. `/codeaistats:show` sends the totals right away and shows your week.

## What is sent

For each day:

- sessions, messages and replies
- five-minute blocks of activity
- tokens, and output tokens per model
- lines added and removed by edits
- commits
- estimated cost, visible only to you

Each request also includes the plugin version, the operating system and a salted SHA-256 hash of your computer name and home directory, which only serves to tell your computers apart.

## What is never sent

- the text of your conversations, or their titles
- project names, file names or paths
- your computer name, user name or email

The complete list of fields is the `Day` struct in [`internal/transcripts/transcripts.go`](internal/transcripts/transcripts.go). The request is built in [`internal/report/report.go`](internal/report/report.go).

## Development

Requires Go 1.27. There are no dependencies outside the standard library.

| Command | Description |
|---|---|
| `go test ./...` | Run the tests |
| `go run ./cmd/package` | Build the plugin binaries for all platforms into `plugin/run` |
| `go run ./cmd/devserver` | Start a local stand-in for the API on `127.0.0.1:5391`, with the token `trial-token` |

Set `CODEAISTATS_URL` to point the plugin at a different server.

## License

[MIT](LICENSE)
