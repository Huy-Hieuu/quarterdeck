# quarterdeck

quarterdeck is the dashboard for one person who runs many AI agents.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/deck-light.png">
  <img src="docs/deck-dark.png" alt="The deck: five decisions on the left, one time line per agent on the right, quota at the bottom">
</picture>

It answers three things at a glance: what waits for you, what is stuck, and what the rest is doing.
The picture shows the built-in demo with an invented fleet.

## Start

You need Go 1.24 or newer, on macOS or Linux.

```sh
git clone https://github.com/Huy-Hieuu/quarterdeck
cd quarterdeck
go run . serve --demo
```

Open <http://127.0.0.1:4180/>.
The demo needs no other tool and no config.

To keep the binary, run `go build` and start `./quarterdeck serve` with your own config.

## What you see

- **Decisions** on the left are cards: the question, what it is about, the options, and which one the agent recommends.
  Press a number to pick one, and the short reply is on your clipboard, ready to paste.
- **Ask about a decision** in the same card when you forgot what it is.
  The answer names its source and stays with the card.
- **The time line** has one lane per agent.
  Grey is past work, red is time lost to a block, amber is time spent waiting for you.
- **Quota** shows what is left per account, when it is full again, and how many saved resets you have and when they end.
- **7 days** shows whether the work is split evenly and which errors keep coming back.
- **The strip** at `/strip` is the same news in a narrow column for the side of your screen.

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: light)" srcset="docs/strip-light.png">
    <img src="docs/strip-dark.png" width="340" alt="The strip: decisions, agents and quota in one narrow column">
  </picture>
</p>

| Key | Does |
| --- | --- |
| `1` to `9` | pick an option |
| `z` | undo |
| `j` `k` or the arrows | next, previous decision |
| `/` | ask or type a reply |
| `b` `q` `n` | now, quota, 7 days |
| `t` | light or dark |

## Config

The file is `~/.config/quarterdeck/config.json`, or any file you pass with `--config`.
Every key is optional, and an unknown key is an error, so a typo does not stay hidden.

```json
{
  "lang": "en",
  "firstmate_homes": [{ "name": "first mate", "path": "~/firstmate" }],
  "ask": {
    "command": ["claude", "-p", "--tools", "", "--strict-mcp-config", "--setting-sources", "", "--no-session-persistence"]
  },
  "repeats": [
    { "name": "Registry down", "words": ["registry", "cannot pull"], "why": "every build uses the same mirror", "fix": "add a second mirror" }
  ]
}
```

[config.example.json](config.example.json) is a longer example.

| Key | Meaning | Default |
| --- | --- | --- |
| `lang` | `en` or `vi` | `en` |
| `port` | port on 127.0.0.1 | `4180` |
| `hours` | past hours on the time line, 2 to 24 | `6` |
| `names` | short names for tasks, by task id | |
| `away_after_minutes` | after this long without you, the page sums up what finished | `120` |
| `ask` | command that answers a question about a decision | off |
| `deliver` | command that sends the reply you picked | off, the reply is copied |
| `rewrite` | command that shortens a status sentence | off |
| `repeats` | word groups that count as the same error | network, login, CI, rate limit |
| `friction_log` | Markdown table with the causes of repeated problems | |
| `trusted_link_hosts` | hosts you know, such as your own Git server; a link to any other host shows the host next to its label | `github.com`, always trusted |

### Your own commands

`ask`, `deliver` and `rewrite` take a `command` as a list of arguments and a `timeout_seconds`.
quarterdeck starts the command directly, without a shell, and kills it with all its children when the time is up.

- `ask` gets the decision and your question as text on its input.
  It prints `{"answer": "...", "source": "..."}` or plain text.
  One question runs at a time.
  The command runs with your own rights, and quarterdeck does not lock it in.
  The text it gets comes from agents, so it must be a command without tools, one that can only answer.
- `deliver` gets `{"id", "agent", "task", "question", "reply"}` as JSON on its input.
  It runs after `undo_seconds` (8 by default), so you can still take the reply back.
  A reply is sent at most once, and a restart never sends an old one.
- `rewrite` gets one status report and prints one sentence.
  A sentence with a number or a name that the report does not have is thrown away.

## Where the data comes from

Each source is optional and has its own time limit.
When one is missing or slow, the page says so and the rest keeps working.

| Source | What it adds | How it is read | How often |
| --- | --- | --- | --- |
| [firstmate](https://github.com/kunchenguid/firstmate) homes | agents, tasks, decisions, effectiveness | files in the home, read only | 3 seconds |
| Rex | whether a terminal is really working | `rex` command | 3 minutes |
| `omp usage` and `quota-axi` | quota, saved resets and when they end | both commands, merged | 5 minutes |
| [Lavish](https://github.com/kunchenguid/lavish-axi) boards | comments that no agent has read | `lavish-axi` command | 1 minute |

Status sentences are made by fixed rules, not by a model.
When a record has no options, the card shows the plain question and the full record on demand.
quarterdeck never makes up options.

`quarterdeck snapshot` prints the same data once as JSON.

## What it never does

- It never writes to a firstmate home and never starts, stops or steers an agent.
- It never uses a saved reset or changes an account.
- It never listens on the network: only this computer can open the pages, on 127.0.0.1, with a check of the host, the origin and a fresh token on every change.
- It never sends a reply or calls a model unless you configured the command for it.
- It never loads anything from another server: no fonts, no scripts, no tracking.

It keeps two small files in `~/.local/state/quarterdeck`: the last snapshot, and what you answered and saw.
The folder is yours alone, and quarterdeck does not start when other users can write to it.

## Development

```sh
go vet ./... && go test -race ./...
```

Go standard library only, plain JavaScript without a build step.

## License

[MIT](LICENSE)
