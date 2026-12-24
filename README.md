# CodeAiStats

A Claude Code plugin that turns your year of AI coding into a city, where every day of work is a building. You get a public or friends-only page, a card for your GitHub README and a weekly comparison with friends.

Unofficial, not affiliated with Anthropic.

Website: [codeaistats.reggis.net](https://codeaistats.reggis.net).

## Install

1. Sign in at [codeaistats.reggis.net](https://codeaistats.reggis.net) and copy your token.
2. In Claude Code run the command below and paste the token when it asks.

```
/plugin install codeaistats --marketplace regisowsky/codeaistats
```

3. Run `/codeaistats:show` to send your totals and see your week.

The `--marketplace` option needs Claude Code 2.1.275 or later, 2.1.292 in a terminal. If the command fails, run `claude update` first.

## How it works

When a Claude Code session starts, the plugin reads the transcripts stored on your computer, adds them up by day and sends the totals to your account. It does this in the background, at most once every 20 hours. `/codeaistats:show` sends the totals right away and shows your week.

A delivery covers the days since the previous one. The whole history still on your computer is sent once when the server does not have it, for example on the first delivery or after you connect another account.

## What is sent

For each day:

- sessions, messages and replies
- five-minute blocks of activity
- tokens, and output tokens per model
- lines added and removed by edits
- commits
- estimated cost, visible only to you

Each request also includes the plugin version, the operating system, the offset of your time zone from UTC and a salted SHA-256 hash of the identifier your operating system gives the computer and of your home directory. The hash only serves to tell your computers apart, and renaming a computer does not change it.

## Advanced statistics (optional)

Off by default. Two choices have to be made: the advanced scope for your account on the website, and the **Advanced statistics** option of the plugin on each computer. The server can switch the advanced scope off, but it cannot switch it on: while the option is off, the plugin does not even compute these statistics. Only you can see them.

With both on, the plugin also sends:

- for each day, the names of your project folders, at most 20 a day, each with its five-minute blocks of activity, tokens, commits and estimated cost
- up to 50 words you use often, each with the number of uses and the number of days

**Projects.** A project is a git repository, known by the name of its root folder. A reply belongs to the project of the files its tools read or edited, else to the last such project of the conversation, else to the working folder, which outside a repository goes by its own name. Your home folder, drive roots and temporary folders are never named.

**Words.** They come only from messages you wrote that are at most 80 words long, with pasted and automatically added blocks removed. A word is 4 to 24 letters with no capital after the first one, and is lower-cased. A token with anything else inside it, such as a digit or a symbol, is dropped as a whole, so addresses, paths, e-mails and most keys never pass. Common Polish and English words are left out, and so is text in scripts written without spaces, such as Chinese, Japanese or Thai. A word is sent only after 5 uses on 3 different days.

**Be aware** that a folder name, or a word you use often, can be your own name, the name of a client or of a product that is not public yet, or a password made of letters only. If that matters to you, stay with the basic scope.

Your messages are not stored or sent. To count words from one delivery to the next, the plugin keeps a file of word counts, `words.json`, in its data directory on your computer. It holds every counted word, also the ones used too rarely to be sent.

**Changing your choice.** Choose the scope on the website and set the option with `/plugin configure codeaistats`. Turning advanced statistics on also sends them for the history still on your computer, so past work is included. Choosing basic on the website deletes the project names and words on the server. Switching the option off stops sending them and deletes `words.json` at the next session start; what was already sent stays on the server until you choose basic on the website.

## What is never sent

- the text of your conversations, or their titles
- file names or paths
- project names, unless you turn advanced statistics on
- your computer name, user name or email, although in advanced statistics a folder name or a frequent word can happen to contain your name

The token goes only to `codeaistats.reggis.net`. No environment variable or setting changes the address, and redirects are not followed.

The complete list of fields is the [`Day`](internal/transcripts/transcripts.go), [`Project`](internal/transcripts/projects.go) and [`Word`](internal/words/history.go) structs. The requests are built in [`internal/report/delivery.go`](internal/report/delivery.go).

## Development

Requires Go 1.27. There are no dependencies outside the standard library.

| Command | Description |
|---|---|
| `go test ./...` | Run the tests |
| `go run ./cmd/package` | Build the plugin binaries for all platforms into `plugin/run` |
| `go run ./cmd/devserver` | Start a local stand-in for the API on `127.0.0.1:5391`, with the token `trial-token`; add `-detail advanced` for an account with advanced statistics |

To try the plugin against the stand-in, build it with `go run ./cmd/package -server http://127.0.0.1:5391`.

## Releasing

Raise the version in `plugin/.claude-plugin/plugin.json` and run `go run ./cmd/package -zip`. It writes the archive to `dist/` and prints the `source` entry, with its checksum, for `.claude-plugin/marketplace.json`. Publish the archive on the GitHub release of that version before the entry reaches the main branch.

## License

[MIT](LICENSE)
