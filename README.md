# quarterdeck

quarterdeck tells one person who runs many AI agents what waits for them.
Type one command, read the state, go on with your work.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/terminal-light.png">
  <img src="docs/terminal-dark.png" alt="A terminal: quarterdeck prints five decisions, one stuck task, five agents and the quota of four accounts, then quarterdeck show 1 prints the first decision with its options">
</picture>

It answers three things at a glance: what waits for you, what is stuck, and what the rest is doing.
All pictures show the built-in demo with an invented fleet.

## Start

You need Go 1.24 or newer, on macOS or Linux.

```sh
go install github.com/Huy-Hieuu/quarterdeck@latest
quarterdeck --demo
```

The demo needs no other tool and no config.
If your shell does not find the command, add `$(go env GOPATH)/bin` to your `PATH`.

For your own fleet, write a [config](#config) and type `quarterdeck`.

## In the terminal

| Command | Does |
| --- | --- |
| `quarterdeck` | prints the overview and ends |
| `quarterdeck show 2` | prints decision 2 in full: what it is, the options, the recommendation, the link |
| `quarterdeck watch` | the live view, where you can answer |
| `quarterdeck serve` | the [web page](#on-the-web-page) |
| `quarterdeck date "call Ana friday 9pm"` | notes a date of yours |
| `quarterdeck card check card.json` | says what is wrong with a [decision card](#decision-cards) |
| `quarterdeck snapshot` | reads every source now and prints JSON |
| `quarterdeck help` | all commands and flags |

The overview is short: a long list ends with "+N more", and `--all` prints every row.
`--json` gives the same data to a script.
In a pipe there is no color and no control code, and `NO_COLOR` turns the color off everywhere.

While `serve` or `watch` runs, the overview takes its fresh data and prints in about 13 ms.
Without them it prints data that is up to two minutes old, and says how old it is.
When there is none, it reads the sources first, which can take a few seconds, and a progress line says what it waits for.

### The live view

`quarterdeck watch` stays open and lets you answer.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/watch-light.png">
  <img src="docs/watch-dark.png" alt="The live view: a decision with a small drawing of what the first choice changes, two choices, the next decisions below, and team, quota and dates on the right">
</picture>

- **One decision at a time**, with a picture of how it works now.
  `Tab` shows on the picture what each choice changes, before you pick one.
- **What waits after it** is a short list below the card.
- **Team, quota and dates** stand beside it, and each opens as a page.
- **Dates** (`d`) are yours, those of your agents and the ends of saved resets that matter.
  Press `+` and type one line, such as `call Ana friday 9pm`; you see how it was read before you save it.
  When a date with a time arrives, it becomes a card.
- **The work ledger** (`l`) says what is done, what runs, what waits for whom and what nobody started.
  Work whose last check is older than 30 minutes is drawn as not checked, never as done.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/phone-light.png">
  <img align="right" src="docs/phone-dark.png" width="300" alt="The live view on a phone, 45 columns wide: the same card in one column, and over it the open ring with Back, Tasks, Read, Quota, Reload and Next">
</picture>

It fits a phone too: below 96 columns or 24 rows everything stands in one column, and when the keyboard is open only the question and its choices stay.
A round button stands at the bottom there, in reach of your thumb.
Hold it and a ring of six items opens: go back, the tasks that run now, the whole decision to read closely, the quota, reload, and the next decision.
Slide toward one, read its name above your finger, and let go.
Let go in the middle and nothing happens.
A short tap works too: it leaves the ring open for a second tap.
The ring only moves between screens and never answers a decision, and the way back leads to the same decision, the same rows and the words you had typed.
Mouse and touch do everything the keys do.

| Key | Does |
| --- | --- |
| `1` to `9` | pick a choice |
| `Tab` | preview the next choice on the picture |
| `Enter` | take the previewed choice, open or end a row |
| `z` | undo |
| `0` | later: tomorrow, next week, or until it changes |
| `j` `k` or the arrows | next, previous |
| `/` | talk the decision over, nothing is decided |
| `c` | decide in your own words |
| `h` | ask the team your last question, with a [`forward` command](#questions-for-the-team) |
| `v` | the picture in full, or the record |
| `+` | add a date |
| `d` `l` `q` `n` `a` | dates, work ledger, quota, 7 days, team |
| `o` | open the link |
| `m` | go to the new decision |
| `t` | other colors |
| `r` | read everything again, and start a new version if there is one |
| `<` `>` | move the lit border between two panels |
| `s` | light the next border |
| `?` | all keys |
| `Esc` | close what is open, then quit |
| `Ctrl-C` | quit |

A pick puts the short reply on your clipboard, or sends it with your own [`deliver` command](#your-own-commands).
A reply that does not arrive is copied, and the view says so.
Over SSH the reply goes to the clipboard of your own computer if your terminal allows it.

`t` goes through six looks and the last one is kept; `--theme` sets one: `dem`, `tokyo`, `am`, `giay`, `ro`, or `ansi`, which uses the 16 colors of your terminal.
After an update there is no need to quit: the first line says "new version · r", and `r` starts it in the same place.
The open decision and what you typed stay, a reply in its undo time goes out first, and a version that does not start changes nothing.
`r` also takes over a changed config.
Things move only when something changed, and the mark of a working agent breathes slowly.
`--motion less` or `REDUCE_MOTION=1` keeps everything still, and over SSH that is the default.
To select text with the mouse, hold `Shift` (`Option` in some terminals).

Drag a border to give a panel more room: between the card and the panels beside it, between those panels, and above "Up next".
It lights up under the pointer, and a double click brings the usual size back.
Pull the middle border to the right edge and only the card is left; pull it back from there.
The sizes are kept as shares of the window, so they fit after a restart and in any window.

You can have the web page and any number of live views open at the same time.
One process keeps the answers and the others talk to it, so all of them agree and a reply is sent at most once.

## On the web page

```sh
quarterdeck serve --demo
```

Open <http://127.0.0.1:4180/>.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/deck-light.png">
  <img src="docs/deck-dark.png" alt="The deck: five decisions on the left, one time line per agent on the right, quota at the bottom">
</picture>

- **Decisions** on the left are cards: the question, what it is about, the options, and which one the agent recommends.
  Press a number to pick one, and the short reply is on your clipboard, ready to paste.
  A [decision card](#decision-cards) adds a picture, and pointing at a choice shows what it changes.
- **Ask about a decision** in the same card when you forgot what it is.
  The answer names its source and stays with the card.
- **The time line** has one lane per agent.
  Grey is past work, red is time lost to a block, amber is time spent waiting for you.
- **Quota** shows what is left per account, when it is full again, and how many saved resets you have and when they end.
- **On a phone** the page stands in one column and has the same round button and ring as the live view.
- **Dates** shows what is coming and what is done or not, as in the terminal.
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
| `b` `d` `q` `n` | now, dates, quota, 7 days |
| `t` | light or dark |

## Config

The terminal and the web page use the same file: `~/.config/quarterdeck/config.json`.
To use another one, set `QUARTERDECK_CONFIG` to its path or pass `--config`.
Every key is optional.
A key this version does not know is left out and named in a quiet note, so a newer config still works and a typo does not stay hidden.
A running view reads a changed config when you press `r`.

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
| `projects` | the name to show for a project, by repo, by the start of a task id such as `ws-`, or by agent | |
| `away_after_minutes` | after this long without you, the page sums up what finished | `120` |
| `ask` | command that answers a question about a decision | off |
| `deliver` | command that sends the reply you picked | off, the reply is copied |
| `forward` | command that takes a question to your agents when the record does not answer it | off |
| `replies` | folder with [the answers to those questions](#questions-for-the-team) | |
| `rewrite` | command that shortens a status sentence | off |
| `repeats` | word groups that count as the same error | network, login, CI, rate limit |
| `friction_log` | Markdown table with the causes of repeated problems | |
| `cards` | folder with [decision cards](#decision-cards) | |
| `work` | file with [dates and work](#dates-and-work) | |
| `trusted_link_hosts` | hosts you know, such as your own Git server; a link to any other host shows the host next to its label | `github.com`, always trusted |

### Your own commands

`ask`, `deliver`, `forward` and `rewrite` take a `command` as a list of arguments and a `timeout_seconds`.
quarterdeck starts the command directly, without a shell, and kills it with all its children when the time is up.

- `ask` gets the decision and your question as text on its input.
  It prints `{"known": true, "answer": "...", "source": "..."}` or plain text.
  `known` is `false` when the record does not hold the answer.
  One question runs at a time.
  The command runs with your own rights, and quarterdeck does not lock it in.
  The text it gets comes from agents, so it must be a command without tools, one that can only answer.
- `deliver` gets `{"id", "agent", "project", "task", "question", "reply"}` as JSON on its input, and `context` when you talked it over first.
  It runs after `undo_seconds` (8 by default), so you can still take the reply back.
  A reply is sent at most once, and a restart never sends an old one.
- `rewrite` gets one status report and prints one sentence.
  A sentence with a number or a name that the report does not have is thrown away.

### Questions for the team

The helper behind `ask` knows only the record of a decision.
When it says `"known": false`, the question goes on to your agents through `forward`, and the card says that it waits for the answer.
`h` sends the last question on yourself, also when the helper did answer.
Without an `ask` command every question goes straight to the agents.

`forward` gets this as JSON on its input:

```json
{
  "id": "data/move-backups",
  "agent": "data",
  "project": "Storage",
  "task": "data/move-backups",
  "question_id": "3f9a1c20b7de",
  "question": "How long does a restore take?",
  "record_question": "Switch the backups to the new storage?",
  "talk": "me: How long does a restore take? / helper: The record does not say."
}
```

`question` is yours, `record_question` is the decision it is about, and `talk` is the end of the conversation in one line.
Exit code 0 means that the question arrived, and then it is never sent again.
After any other exit code the card says so and `h` tries again with the same `question_id`, so your command can drop one it already has.

The answer is a file in the `replies` folder, named `<question_id>.json`:

```json
{
  "question_id": "3f9a1c20b7de",
  "answer": "About 40 minutes, measured last week.",
  "source": "the restore test",
  "at": 1735689600
}
```

`source` and `at` may be left out; `at` is in Unix seconds or like `2025-01-01T00:00:00Z`.
Write it under another name first and rename it, so it is never read half written.
The answer shows in the talk within a few seconds, and the decision is marked `answered` in the list until you open it.
It decides nothing: the choices stay as they are.
The first answer to a question stays, and a file for any other id is left alone.

## Decision cards

A record of an agent is often long and full of names only the agent knows.
A decision card says the same in plain words, with a picture.
Your first mate, or any script, writes one JSON file for each decision into the `cards` folder.

```json
{
  "id": "data/move-backups",
  "project": "Storage",
  "topic": "Backups",
  "question": "Switch the backups to the new storage?",
  "why": "The new storage costs half, and a full restore from it worked.",
  "options": [
    { "label": "Switch", "why": "Starts tonight. The old copies stay for 30 days.", "recommended": true, "reply": "switch" },
    { "label": "Not now", "why": "Both run side by side, asked again in a week.", "reply": "not now" }
  ],
  "link": "https://git.example.com/data/pull/91",
  "pic": {
    "kind": "flow",
    "nodes": [["app", "App"], ["dump", "Nightly"], ["old", "Old store", "PROD"]],
    "links": [["app", "dump"], ["dump", "old"]],
    "focus": "old",
    "choices": [
      { "add": [["new", "New store", "dump", "", "half price"]], "drop": ["old"], "say": "The old store stays 30 days" },
      { "add": [["new", "New store", "dump", "", "on trial"]], "say": "Both run side by side for a week" }
    ]
  }
}
```

Only `id` is required: it is `asks[].id` of `quarterdeck --json`.
`project` says what the decision is about and stands first on the card, `topic` names it in two or three words.
Without `project` the names under `projects` in the config come next: for the start of the task id, for the repo, then for the agent.
After them it is the plain `repo` of the backlog row or the `project` of the task's meta file.
When none of them names it, the card says "project unknown", never a guess.
The name of the file does not matter, as long as it ends with `.json`.
The words of the card replace those of the record, and the full record stays one key away.

A picture has one of three kinds:

| `kind` | Shows | Parts |
| --- | --- | --- |
| `flow` | how something runs | `nodes`: `[id, words, small words]`, and `links`: `[from, to]` |
| `time` | what happens when | `points`: `[id, when, words]` |
| `bars` | amounts | `rows`: `[id, words, number from 0 to 100]`, and a `unit` |

`focus` is the part the question is about.
`choices` has one entry for each option, in the same order:

- `add` puts in new parts: `[id, words, after, before, small words]` in a flow, `[id, when, words, after]` on a time line.
- `drop` crosses parts out.
- `set` gives parts, by id, other small words, another time or another number.
- `say` is one short line about what follows.

`quarterdeck card check *.json` names mistakes and texts that are too long for a phone.
A picture with a mistake is left out and the words stay.

With a `cards` folder the order changes, because your first mate has said what matters.
Decisions with a card come first, then those that arrived during the last 24 hours.
All others stand in one closed group with a count, so nothing is lost and nothing shouts.
A card whose decision is closed is ignored.

## Dates and work

Your own dates come from you: the key `+`, the web page, or `quarterdeck date`.
What your agents know comes from the `work` file:

```json
{
  "checked": "2026-12-24T10:38",
  "dates": [
    { "when": "2026-12-28T09:30", "title": "Launch meeting", "who": "you", "prep": "Read the numbers first" },
    { "when": "2026-12-30", "title": "Beta in the store", "tentative": true }
  ],
  "work": [
    { "title": "Price page", "group": "Shop", "state": "done", "at": "2026-12-23", "proof": "https://git.example.com/shop/pull/12" },
    { "title": "Product photos", "state": "others", "waits": "client", "at": "2026-12-21" }
  ]
}
```

`state` is `done`, `running`, `you`, `others` or `planned`.
`checked` is when somebody last looked, for the whole file or for one piece of work.

## Where the data comes from

Each source is optional and has its own time limit.
When one is missing or slow, quarterdeck says so and the rest keeps working.

| Source | What it adds | How it is read | How often |
| --- | --- | --- | --- |
| [firstmate](https://github.com/kunchenguid/firstmate) homes | agents, tasks, decisions, effectiveness | files in the home, read only | 3 seconds |
| Rex | whether a terminal is really working | `rex` command | 3 minutes |
| `omp usage` and `quota-axi` | quota, saved resets and when they end | both commands, merged | 5 minutes |
| [Lavish](https://github.com/kunchenguid/lavish-axi) boards | comments that no agent has read | `lavish-axi` command | 1 minute |
| [cards](#decision-cards) and [work](#dates-and-work) | plain words, pictures, dates, what is done | files, read only | 3 seconds |

Status sentences are made by fixed rules, not by a model.
When a record has no options, the card shows the plain question and the full record on demand.
quarterdeck never makes up options.

## What it never does

- It never writes to a firstmate home and never starts, stops or steers an agent.
- It never uses a saved reset or changes an account.
- It never listens on the network: `serve` and `watch` open a port on 127.0.0.1 only, with a check of the host, the origin and a fresh token on every change.
- It never prints a control code from a record: colors, cursor moves and links that hide in the text of an agent are removed.
- It never sends a reply or calls a model unless you configured the command for it.
- It never loads anything from another server: no fonts, no scripts, no tracking.

It keeps a few small files in `~/.local/state/quarterdeck`: the last snapshot, what you answered and saw, your own dates, the sizes of the panels, whether you used the round button, and which process keeps the answers.
The folder is yours alone, and quarterdeck does not start when other users can write to it.

## Memory and CPU

Measured on an Apple silicon Mac on 24 December, with a real fleet of 5 agents, 303 records of decisions and a decision card for the ones that matter.
CPU is the CPU time from `ps` over ten minutes, as a share of one core.
Memory is the resident size from `ps` at the end.

| | CPU | Memory |
| --- | --- | --- |
| `watch`, alone | 1.5 %, and 1.0 % for the commands it starts | 34 MB |
| `watch`, next to a running `serve` | 0.4 % | 20 MB |
| `serve` | 1.2 %, and 0.9 % for the commands it starts | 30 MB |

The terminal of `watch` was in front with a working agent on the screen, so its mark was breathing.
Behind another window it draws nothing until something changes.

The overview takes 13 ms next to a running `serve` or with a recent snapshot (median of 50 and of 20 runs).
Without any snapshot it took 4.6 to 5.7 seconds in three runs, nearly all of it waiting for the quota and Rex commands.
You can check your own numbers: a running `serve` tells its CPU seconds on `/api/health`.

## Development

```sh
go vet ./... && go test -race ./...
```

Go standard library only, plain JavaScript without a build step.
The terminal and the web page share their data, their rules and their [words](internal/say/words.json).

## Thanks

The look of the live view is inspired by [abtop](https://github.com/graykode/abtop) (MIT).

## License

[MIT](LICENSE)
