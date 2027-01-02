# quarterdeck

quarterdeck tells one person who runs many AI agents what waits for them.
Type one command, read the state, go on with your work.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/terminal-light.png">
  <img src="docs/terminal-dark.png" alt="A terminal: quarterdeck prints five questions to decide now, three things to do now and what is broken, then quarterdeck show 1 prints the first question with its options">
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
`QUARTERDECK_DEMO=cards quarterdeck watch --demo` shows it as a config without [matters](#matters) looks.
If your shell does not find the command, add `$(go env GOPATH)/bin` to your `PATH`.

For your own fleet, write a [config](#config) and type `quarterdeck`.

## In the terminal

| Command | Does |
| --- | --- |
| `quarterdeck` | prints the first page and ends: what to decide, what to do and what is broken |
| `quarterdeck show 2` | prints decision 2 in full: what it is, the options, the recommendation, the link |
| `quarterdeck watch` | the live view, where you can answer |
| `quarterdeck serve` | the [web page](#on-the-web-page) |
| `quarterdeck date "call Ana friday 9pm"` | notes a date of yours |
| `quarterdeck card check card.json` | says what is wrong with a [decision card](#decision-cards) |
| `quarterdeck snapshot` | reads every source now and prints JSON |
| `quarterdeck rules` | the [writing rules](#writing-rules) for all text on the screen, `--json` with the limits |
| `quarterdeck help` | all commands and flags |

The live view and the web page open with the same page, with the same rows in the same order.
Each group shows at most five rows and says how many more there are.
What has a day stands first, and what has passed its day is only a count.
`--all` prints every row, and after them the agents and the quota.
`--json` gives the same data to a script.
In a pipe there is no color and no control code, and `NO_COLOR` turns the color off everywhere.

While `serve` or `watch` runs, the command takes its fresh data and prints in about 13 ms.
Without them it prints data that is up to two minutes old, and says how old it is.
When there is none, it reads the sources first, which can take a few seconds, and a progress line says what it waits for.

### The live view

`quarterdeck watch` stays open and lets you answer.
With [matters](#matters) it opens on one page that says what to decide, what to do and what is broken:

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/home-light.png">
  <img src="docs/home-dark.png" alt="The first page of the live view: under today's date the questions to decide now, one line each, then the things to do now with their dates, then what is broken, and a line that says how many rows have passed their day">
</picture>

Choose one matter and only its own questions are left:

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/watch-light.png">
  <img src="docs/watch-dark.png" alt="One matter in the live view: one of its questions is open, each answer has a bar with a mark at what is needed, and all else of the matter is one line at the foot">
</picture>

- **You never lose the thread.**
  With [`matters`](#matters) the view opens on a first page that fits on one screen: what you must decide now, what you must do now, and what is broken, with at most five rows each.
  Under a group stands how many more there are and the key that shows them.
  The order is fixed in code and asks no model: first what has a date that is still ahead, then what names money, a client or PROD, then the newest, and last what cannot start yet.
  When the day of a question or a task has passed, or what it waited for is over, it leaves that page and waits under `/j`, "Is it still needed?": `Space` closes the chosen row, `Backspace` brings it back, and nothing closes by itself.
  `Enter` opens a row, and `Esc` goes back to it.
  `/s` shows the questions of all your clients and projects in the same order: a digit answers the open one, and the next one opens in its place.
  `Backspace` takes the answer back, and an answer that nobody can undo later waits three times as long before it is sent.
  The other questions are a line each, with the answer that is recommended and a red `!` where that one cannot be undone; `↑` and `↓` or a click open another one.
  Choose a matter in the list to see only its own questions.
  Where the writer gave numbers and how much is needed, each answer has a bar with a mark at the need; without both there is no bar.
  What you do by hand, such as signing a page, is no question: it is counted apart and stands behind `.`, where `/x` marks it as done.
  `.` on the first page or on all questions opens the overview: for each matter where it stands, who said what last, what waits for you, what you pinned, what waits for others, and the next step, always in this order.
  Nothing is cut short there: the page scrolls, and `PgDn` goes one screen on and stops where a matter starts.
  A matter that changed since you saw it has a green bar, the list counts them, and `/u` says that you saw them all.
  On the first day nothing is new: news starts from your first look.
  `Enter` opens the details of a question and folds them again, and never answers.
  When a writer does not say whether an answer can be undone, the page says so.
  A message that goes out is shown in full before you send it.
  A question that came in plain words, without answers, is folded to two lines: you agree with the reply it names, or have it asked again with answers.
  All else of a matter is one line at the foot that counts it, with what is new: `.` opens what was just said and by whom, what was decided or sent, what waits for others, and dates, notes and links to remember, and `.` folds it again.
  `/v` opens the whole card of a question with its picture and the talk about it, and the card says on its first line which matter it belongs to and what was said last.
  On a card `←` and `→` go from card to card and `↑` and `↓` read the open one: no arrow takes it off the screen, and `Esc` leads back to its matter.
  What opens a question or a card never answers it: for a moment after it came a digit, a click and `Enter` do nothing, and a digit with letters after it is a message.
  `/p` pins the chosen row where it stands, so that it is never folded away, and `/p` again takes the pin off.
  The row "+ Write a line of your own for this matter" keeps a note of yours; `/y` copies the row.
  `/x` marks a line that waits for you as done when you did it yourself, and `Backspace` brings it back.
  Type to ask [your own agent](#ask-your-own-agent) about the matter.
- **Three parts, and the middle is the widest.**
  Drag the edge of the list or of the right side with the mouse.
  With the keys, `/<` and `/>` make the middle narrower or wider, and then the arrows move one edge at a time.
  A click on an edge, or `/[` and `/]`, folds that side away and brings it back.
  Beside matters the right side is folded until you ask for it, so that a question stands alone.
  The widths are kept, and `/|` gives the usual ones back.
  On a very wide screen the lines of the middle do not grow longer than a person reads well: the rest is air around it.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/card-light.png">
  <img src="docs/card-dark.png" alt="A decision in the middle: over it the matter it belongs to and what was said last, then the question, three lanes that compare how it runs now and with each choice, a small table of cost, time and risk, two choices and a box to write to the agent">
</picture>

- **Everything that waits for you is one list** on the left: the decisions of your agents and the rows of the [work file](#dates-and-work) with the state `you`.
  What is due within a day comes first, then project by project, and last the answers you have not read.
  The arrows or a click choose a line, and the middle follows at once.
  The list never moves by itself: what is new is a quiet `+1` until you move.
  An answered line stays in its place, marked, for as long as you can take it back, and the next item opens at once.
  With matters the list is short: all questions, the matters that ask something with how many, and one line each for the matters with news, the answers you did not read and the quiet matters.
  The arrows stop at its ends.
- **One decision at a time, as a chat** with the agent that asks.
  Its question comes first, then the choices, then what you wrote to each other.
- **What each choice leads to** stands on the card, one row for each choice: how it runs now and with each choice, its steps joined by arrows, and how it ends at the right.
  Steps they share are quiet, the step that differs is lit.
  Up to three facts, such as cost, time and risk, stand under the lanes as a small table.
  `Tab` goes from choice to choice and lights its lane before you pick one.
  The rows are short so that all choices stay in sight; `/v` shows the same lanes as boxes side by side.
- **Just type** to write to the agent that asks, as many messages as you like, with a [`forward` command](#talk-with-your-agents).
  Nothing has to be opened first, and nothing you write decides anything.
  Under each message stands how far it is: sending, sent, answering, or not sent.
  An answer that comes while you look at another decision puts a mark on its line.
  The talk and the words you did not send stay with their item.
- **`/` then one key is a command**, and the list of them is on the screen while `/` waits.
  The digits `1` to `9` pick a choice while the box is empty.
- **Ask your own agent in every section**: team, tasks, quota, dates and the work list have the same box, with an [`agent` command](#ask-your-own-agent).
  Choose a row and type, and the question goes out with the section, the row and what is on the screen.
  The answer comes piece by piece beside the section, and a row the agent changed is marked for a moment.
  What cannot be taken back is one line that names exactly what happens, and waits for `y` or `n`.
- **Only what you have to decide** is a card.
  What agents write to each other is one quiet line, and `/i` shows it.
- **Not yours, or not clear?**
  `/x` tells the agent to handle it, `/w` asks it to write the card again in plain words.
- **Without the list**, folded away or in a small window, one line under the chat says what comes next, and how many more.
  `/l`, or a click on that number, opens all of them in the work list.
  `Enter` on a waiting row there opens it, and `Esc` goes back to the same row.
- **Team, quota and dates** stand small beside the chat when the window is wide enough, and each opens as a page.
- **The tasks of each mate** (`/t`) are one short group for every mate: what truly runs now, what is stuck, what waits for you, and what was done today or this week, three rows of each.
  What is parked or waits for somebody else is one folded line.
  `Enter` opens one mate in full, and the right side says what the chosen row is about.
- **Every task of the team** (`/a`), once you set up [`team`](#tasks-of-the-team): each mate folds and opens, with what it does, what waits and for whom, and what is done.
  `/k` clears what is done and safe, after a `y` to the list of names.
- **Which work uses which account** stands on the page of the accounts (`/q`), and a session goes to another one with two keys and a `y`, once you set up [`accounts`](#accounts-and-sessions).
- **How long an account lasts** is an estimate from the last hours: "empty in 6 h" on its row, and the agent answers with the same time and when the account is full again.
- **A saved reset that ends** within a day is named above the card, with the time that is left.
- **A login that ends** is named there too, five days before, and one press of its button on the page of the accounts starts [a new one](#log-in-again).
- **Back from a break**: one line says what came while you were away, and `/b` lists it: to decide, to read, done.
- **Focus** (`/f`) keeps what is new out of the list, without a sound, for two hours or until `/f` again.
  The first line only counts it, and names how many of them cannot wait.
  All your open screens agree, and what was kept away comes after it, with the same list as `/b`.
- **Find** (`//`) looks while you type, with or without accents, in decisions, work, dates, your answers and what was done.
  What still waits for you comes first, `Enter` opens it, and shows the full text of anything older.
- **Dates** (`/d`) is a month, with weeks from Monday, and the day you chose beside it.
  Today is in brackets, and the line above the month says which weekday and date it is.
  Each day has a count and one sign: `✓` all done, `○` something open, `!` something overdue, `·` nothing to mark.
  The day lists your dates, those of your agents, the work and the decisions due then, and what was done on it, in time order, each with a sign for done or open.
  The arrows choose a day, `PgUp` and `PgDn` the month, `Home` is today, and `Tab` walks the lines of the day.
  `Enter` or `/x` marks an open date as done, and `/x` on a done one opens it again.
  What is overdue stays on top of today until it is done.
  With a [`calendar` command](#your-own-calendar) the events of your own calendar stand there too: you never mark them as done, they have passed, run now or come.
  In a narrow window the day stands below the month, and the month gets smaller first.
  Press `/+` and type one line, such as `call Ana friday 9pm`; you see how it was read before you save it.
  When a date with a time arrives, it becomes a card.
- **The work list** (`/l`) says what is done, what runs, what waits for whom and what nobody started.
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
| `Tab` | light what the next choice leads to |
| `Enter` | take the previewed choice, open or end a row |
| any letter | write: to the agent that asks, or in a section and on a matter to your own agent |
| `.` | on a matter: all that is folded at its foot, and back to the questions; on the first page and on all questions: the overview of the matters, and back |
| the arrows | next, previous: decision, row or section; with matters `↑` `↓` read the open card |
| `Backspace` | undo |
| `y` `n` | yes or no to what your agent proposes |
| `/` | the commands, each one more key: |
| `/z` | undo |
| `/0` | later: tomorrow, next week, or until it changes |
| `/c` | decide in your own words |
| `/x` | skip: the agent closes it or handles it; on a matter, for a line without answers: it is done, and on a line under "marked as done" it is not done after all |
| `/w` | not clear: have the card written again |
| `/h` | send a message again that did not arrive |
| `/v` | the picture in full (the lanes of a flow as boxes), or the record; on a matter: the whole card of the question |
| `/+` `/e` | add a date, change the chosen one |
| `←` `↑` `↓` `→` | on the dates: the day before or after, the week before or after |
| `PgUp` `PgDn` `Home` | on the dates: the month before or after, today |
| `Tab` `Shift-Tab` | on the dates: the next or the last line of the chosen day |
| `Enter` `/x` | on the dates: mark the chosen date as done, or open its decision; `/x` on a done date opens it again |
| `/s` `/a` `/q` `/d` | the questions (of all matters, when there are any), team and work, quota, dates |
| `/j` `Space` | the questions and tasks whose day has passed; there, the space bar closes the chosen row |
| `/t` `/l` `/n` `/i` | straight to one of the pages of team and work: tasks of each mate, work list, 7 days, notes between agents |
| `/p` `/y` | on a matter: pin the chosen row or a note of yours (again to take it off), copy the row |
| `/u` | you saw all matters: the marks of news go |
| `/b` | what came since you were away, or today: the matters first, each with its new lines |
| `/f` | focus: what is new waits for 2 hours, again to end it |
| `//` | find words in decisions, work, dates, answers and matters, also in what is done; `Enter` opens the matter of a hit |
| `/o` | open the link |
| `/k` | on the quota: log in to the chosen account again, or cancel that; on the team: clear what is done |
| `/m` | go to the new decision |
| `/g` | other colors |
| `/r` | read everything again, and start a new version if there is one |
| `/<` `/>` | make the middle narrower or wider; then `←` `→` move one edge, `Tab` takes the other one, `0` gives the usual widths, `Enter` keeps it and `Esc` brings back what was |
| `/[` `/]` | fold the list or the right side away, and bring it back |
| `/\|` | the usual widths |
| `?` | all keys |
| `Esc` | leave the box, clear it, close what is open |
| `Ctrl-C` | quit |

A pick puts the short reply on your clipboard, or sends it with your own [`deliver` command](#your-own-commands).
A reply that does not arrive is copied, and the view says so.
Over SSH the reply goes to the clipboard of your own computer if your terminal allows it.

`/g` goes through six looks and the last one is kept; `--theme` sets one: `dem`, `tokyo`, `am`, `giay`, `ro`, or `ansi`, which uses the 16 colors of your terminal.
The talk with the agent stands on a ground of its own under a line, from edge to edge, and your words there have another color than its answers.
In `ansi` that ground is blended from the colors your terminal says it has; one that does not say them, or shows fewer colors, keeps the line, a thick bar beside your words and a thin one beside the answers.
After an update there is no need to quit: the first line says "new version · /r", and `/r` starts it in the same place.
The open decision and what you typed stay, a reply in its undo time goes out first, and a version that does not start changes nothing.
`/r` also takes over a changed config.
Things move only when something changed, and the mark of a working agent breathes slowly.
`--motion less` or `REDUCE_MOTION=1` keeps everything still, and over SSH that is the default.
To select text with the mouse, hold `Shift` (`Option` in some terminals).

The first line only says how things stand: how many questions wait for you, what you have to do yourself, what is stuck.
Every page is one `/` and a letter away, and the list of them is on the screen while `/` waits: it shows only what works where you are.
Team and work is one place with five pages, and its title names all five: press one, or walk them with `←` `→`.
`?` shows the keys in groups, the ones of the page in sight first.
The middle never gets narrower than 84 columns, so that a decision is read in full: when the window is small the right side goes first, then the list.
Without the list the overview behind `.` is the way around, and the arrows walk its rows.
Without matters the list of decisions stays down to 72 columns for the middle.
Text in the middle stays at most 124 columns wide, which is still easy to read.
On a wider window the two sides take the rest, the right one first; a side whose width you set keeps it, and the middle has empty margins then.

You can have the web page and any number of live views open at the same time.
One process keeps the answers and the others talk to it, so all of them agree and a reply is sent at most once.

## On the web page

```sh
quarterdeck serve --demo
```

Open <http://127.0.0.1:4180/>.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/deck-light.png">
  <img src="docs/deck-dark.png" alt="The page: under today's date five questions to decide now, one line each, then three things to do now with their dates, then what is broken, and a line that says how many rows have passed their day">
</picture>

- **Now** is the same first page as in the live view and in the terminal.
  A click on a question opens its card, and a click on something to do shows all its words, with a button that says it is done.
  Rows that have passed their day stay on a page of their own until you close each one.
- **A card** is the same chat as in the live view: one decision, what each choice leads to, and your talk with the agent that asks.
  Press a number to pick a choice, and the short reply is on your clipboard, ready to paste.
  Pointing at a choice lights its lane, and a click on a lane only looks.
  The other decisions are one line at the bottom that opens as a list.

<picture>
  <source media="(prefers-color-scheme: light)" srcset="docs/chat-light.png">
  <img src="docs/chat-dark.png" alt="A card on the web page: the question, lanes that compare the choices, a box to write to the agent, and team, quota and dates small on the right">
</picture>

- **Team** has a time line with one lane per agent.
  Grey is past work, red is time lost to a block, amber is time spent waiting for you.
- **Quota** shows what is left of the session (5 hours) and of the week per account, when each is full again, and how many saved resets you have and when they end.
  The org of an account stands after its name (`dana · Team-1`), so two logins of one email are told apart.
- **On a phone** the page stands in one column and has the same round button and ring as the live view.
- **Dates** shows what is coming and what is done or not, as one list.
  The month with its days and the events of your own calendar are in the terminal only.
- **7 days** shows whether the work is split evenly and which errors keep coming back.
- **The strip** at `/strip` is the same news in a narrow column for the side of your screen.
  When the decisions do not fit, it shows the first five of the first page and counts the rest.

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
| `j` `k` or the arrows | on a card: next, previous decision |
| the arrows, `Enter` | on the other pages: walk the rows, open one |
| `s` `.` `j` | on the first page: all questions, everything to do, what has passed its day |
| `Space` | close a row that has passed its day |
| `Esc` | back to the first page |
| `/` | write to the agent, nothing is decided |
| `c` | decide in your own words |
| `x` `w` | skip, have the card written again |
| `b` `a` `d` `q` `n` | now, team, dates, quota, 7 days |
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
| `ask` | command that answers a question about a decision when there is no `forward` | off |
| `agent` | command that answers you in every section of the live view: [your own agent](#ask-your-own-agent) | off |
| `deliver` | command that sends the reply you picked | off, the reply is copied |
| `forward` | command that takes what you write to [the agent that asks](#talk-with-your-agents) | off |
| `replies` | folder with [its answers](#talk-with-your-agents) | |
| `rewrite` | command that shortens a status sentence | off |
| `repeats` | word groups that count as the same error | network, login, CI, rate limit |
| `friction_log` | Markdown table with the causes of repeated problems | |
| `cards` | folder with [decision cards](#decision-cards) | |
| `matters` | file or command with [what you follow over days](#matters) | off |
| `work` | file with [dates and work](#dates-and-work) | |
| `subjects` | log with [what is said about each subject](#the-log-of-subjects) | |
| `accounts` | [open sessions and which account each one uses](#accounts-and-sessions) | off |
| `team` | [every task your mates hold, and which can be cleared](#tasks-of-the-team) | off |
| `calendar` | command that prints [the events of your own calendar](#your-own-calendar) | off |
| `trusted_link_hosts` | hosts you know, such as your own Git server; a link to any other host shows the host next to its label | `github.com`, always trusted |

### Matters

A matter is one line of talk you follow over days: a client, a project.
quarterdeck does not find them itself.
A program of yours writes them, for example from the talk with your first mate, and quarterdeck shows them, remembers what you saw and keeps your pins.

```json
"matters": { "file": "~/firstmate/data/matters.json" }
```

A `file` is read again when it changes.
In its place `"command": ["~/bin/matters"]` runs a program that prints the same, every `every_seconds` (60) with a limit of `timeout_seconds` (30).
`"off": true` turns the matters off.

```json
{
  "matters": [
    {
      "id": "dana-cakes",
      "title": "Dana Cakes",
      "group": "Clients",
      "with": "Dana",
      "now": "Dana chose six cake photos for the order page. The opening hours of her third shop are still missing.",
      "next": "Send the answer about the photos, then ask for the hours of the third shop.",
      "match": ["Dana Cakes", "dana-"],
      "at": "2026-12-24T14:13:00+07:00",
      "items": [
        {
          "id": "order-search", "kind": "you", "due": "today", "at": 1798096380,
          "text": "Which plan for the search? The small one is slow above 2,000 orders a day.",
          "ask": {
            "kind": "choose",
            "q": "Which plan for the search?",
            "options": [
              { "label": "Middle plan", "then": "$45 a month", "reply": "the middle plan for the search", "recommended": true, "value": 5000 },
              { "label": "Small plan", "then": "$20 a month", "reply": "the small plan for the search", "value": 2000 }
            ],
            "measure": "orders a day",
            "need": 2500,
            "because": "Enough for the holidays.",
            "undo": "yes",
            "risk": "another plan takes 10 minutes"
          }
        },
        { "id": "sign", "kind": "you", "text": "Print page 3 of the contract, sign it and send a photo", "do": "Sign page 3 of the contract", "at": 1798096300 },
        { "id": "lemon-first", "kind": "said", "who": "Dana", "text": "The lemon cake goes first, it is the one people ask for.", "at": 1798096260 },
        { "id": "river-hours", "kind": "others", "who": "Dana", "text": "sends the opening hours of the shop by the river", "at": 1798090000 },
        { "id": "offer", "kind": "link", "text": "The offer", "url": "https://docs.example.com/offer", "at": 1798000000 }
      ]
    }
  ]
}
```

| Key of a matter | Meaning |
| --- | --- |
| `id` | stays the same for as long as the matter lives: what you saw and what you pinned hang on it |
| `title` | its name |
| `group`, `with` | what it belongs to, and who is on the other side |
| `now`, `next` | one sentence on where it stands, and the next step |
| `match` | names of projects and starts of decision ids: those decisions stand under this matter |
| `at` | when it changed last, in seconds or as RFC 3339; a matter with a newer `at` than you saw has news |
| `items` | what it keeps, see below |

| `kind` of an item | Is | Stands under |
| --- | --- | --- |
| `said` | what somebody said; `who` names them, `"mine": true` when it was you | Said last |
| `sent` | a message that was sent for you | Said last |
| `draft` | a message that is written and not sent; `body` holds it, and it can have `ask` or `do` as well | the questions, or To do yourself |
| `you` | something that waits for you and is no decision card: a question with [`ask`](#questions-and-chores), something to do by hand with `do` | the questions, or To do yourself |
| `others` | something that waits for `who` | Waiting for others |
| `decided` | a decision, an answer you gave, a price | Decided |
| `date` | a day or an hour to remember; `due` says it in words | Keep in mind |
| `link` | an address; `url` holds it | Keep in mind |
| `note` | anything else worth keeping | Keep in mind |

An item needs an `id` and a `text` of one line; without a `kind`, or with one that is not in the table, it is a `note`.
`body` holds all the words of a message, `at` is when it was said, and `"done": true` takes it off the page but leaves it for find.
Keep the ids stable and change an item in place: the page shows few lines that are right, not a second feed.
A matter or an item without an id or without words is left out and counted in a quiet note.
An `at` that is no time reads as no time: the item stays.
A value of the wrong type, like a number where a name stands, makes the whole file unreadable.

#### Questions and chores

A `you` or a `draft` with an `ask` is a question like a decision card: a digit answers it, `Backspace` takes the answer back, `/0` puts it off and `/c` answers in your own words.
A `you` or a `draft` with a `do` is something only your hands can do, such as signing a page or sending the message from your own mailbox: a few words that say what, counted apart from the questions and never answered.
`text` always holds all the words: it is what a version without these fields shows, and what stays when an `ask` cannot be used.

| Key of `ask` | Meaning | Best length |
| --- | --- | --- |
| `q` | one question that starts with a verb; no second question, and no brackets but those of a number at the end | 48 |
| `kind` | `choose`, `yesno`, `approve`, or `send` for a message that goes out: its words stand in the `body` of the item | |
| `options` | 1 to 9 answers, two or three are best; each has a `label`, what follows in `then`, what is sent in `reply` (without it the label), `"recommended": true` on at most one, a number in `value`, and `gain` and `lose` for the details | `label` 20, `then` 40 |
| `because` | why one is recommended; not shown when none is | 60 |
| `undo` | `yes` or `no`: can the answer be taken back after it was carried out | |
| `risk` | how it is undone, or what cannot be | 40 |
| `measure`, `need` | what the values count, and how much of it is needed: the bars | `measure` 24 |
| `to` | who gets the message | 24 |
| `about`, `changed`, `unsure`, `history` | the background, what is new, what is not certain, and a list of what happened before: only in the details | |

`due` of the item says until when, in words, best in 24 cells.
Write the day in it, as in `31/12`, `13:30 30/12`, `2026-12-31` or `tomorrow`: the first page puts the nearest day on top, and takes a row away when its day has passed.
With `"over": true` the writer says that what the row waited for is over, such as a call, and that nobody said if it is still needed.
The number of a change or a ticket goes to the end of the row in round brackets, as in `Merge the page with the new menu (1482)`: the page shows it behind the words in a quiet colour.
Nothing is made up for a field that is not there: without `undo` the page says that the writer did not say it, two recommended answers count as none, and numbers without `need` and `measure`, or missing on one answer, have no bar.
An `ask` without a question, without answers, with two answers that send the same, or a `send` without a `body` is not used: the item stays a line of plain words and is counted in the quiet note.
Such a line offers the reply it names itself, as in: reply "go on".
With none, or with more than one, it offers only to be asked again.

The answer goes to your [`deliver` command](#your-own-commands) with the id `matter/<matter>/<item>`, and `matter`, `item` and `body` beside the usual fields.
When the program that writes the file sees that the answer arrived, it takes the item out or sets `"done": true`.
A question that is a decision card already is shown once, as the card.

#### Limits and old files

The file may be 4 MB and hold 200 matters with 400 items each.
Of more items the ones that are done go first and then the oldest, never one that waits for you.
A `text` is cut at 400 characters and a `body` at 8000.

A file that is missing or cannot be read takes nothing from the screen while quarterdeck runs.
What was read last stays, and the first line, the page of all matters and the page of each matter say that it is old and from when.
The overview says what is wrong.
The same holds for a file, or an answer of the command, that is valid JSON without a `matters` list, or with a list of which nothing can be used: it counts as not read.
Only `{"matters": []}` says that there are no matters.
The next good file is read by itself.
quarterdeck keeps no copy of your file: when it starts and the file cannot be read, there are no matters until it can.
A command that is not installed is said on the first line as well.

A matter counts as seen only when you can have read it: every new line was in sight, the window had the focus, you pressed a key, clicked or used the wheel in the last 2 minutes, and neither the page of keys nor the commands lay over it.
A pointer that only passes is no sign that you read.
Whether the window has the focus is what your terminal reports: where it reports nothing (tmux without `focus-events on`), the 2 minutes alone decide.
A matter that came new and was never opened stays news until you look, however long that takes.
New lines behind the foot of a matter are counted there, and the matter stays new until `.` has shown them.
They are never folded away behind "older", those further down the page are counted until you go there, and `/u` marks all matters as seen.
The first time quarterdeck reads your matters nothing counts as news.
An answer you give on a decision card stands under "Decided" of its matter as long as the fleet still lists the card.
To keep it longer, the program that writes the file adds it as a `decided` item: quarterdeck does not write into your matters.
What you saw, your pins and what you marked as done are kept by quarterdeck in `matters.json` in `~/.local/state/quarterdeck`, not in your file, so the program that writes the file never has to read them.
A line you marked as done goes to a folded group at the foot of its page, where `/x` brings it back, and it comes back by itself when your program changes its `text`.
Without `matters` the live view is the list of decisions it always was.

### Your own commands

`ask`, `agent`, `deliver`, `forward` and `rewrite` take a `command` as a list of arguments and a `timeout_seconds`.
quarterdeck starts the command directly, without a shell, and kills it with all its children when the time is up.

- `ask` is a helper for when your agents cannot be reached: it is used only without a `forward` command.
  It gets the decision and your question as text on its input.
  It prints `{"known": true, "answer": "...", "source": "..."}` or plain text.
  `known` is `false` when the record does not hold the answer.
  One question runs at a time.
  The command runs with your own rights, and quarterdeck does not lock it in.
  The text it gets comes from agents, so it must be a command without tools, one that can only answer.
- `deliver` gets `{"id", "agent", "project", "task", "question", "reply"}` as JSON on its input, and `context` when you talked it over first.
  The answer to a [question of a matter](#questions-and-chores) also has `matter` and `item`, and `body` when there is a message.
  `kind` is there when you did not choose: `skip` when the agent should close the decision or handle it itself, and `rewrite` when the card was not clear and should be written again.
  `reply` then says the same in words.
  It runs after `undo_seconds` (8 by default), so you can still take the reply back; after three times that when the answer says that it cannot be undone later.
  A reply is sent at most once, and a restart never sends an old one.
- `rewrite` gets one status report and prints one sentence.
  A sentence with a number or a name that the report does not have is thrown away.

### Talk with your agents

With a `forward` command, everything you write in the box goes straight to the agent that asks.
Nothing answers in its place, and nothing you write there decides anything.
Messages leave one at a time in the order you wrote them, and a restart loses none.

`forward` gets this as JSON on its input:

```json
{
  "id": "data/move-backups",
  "agent": "data",
  "owner": "data",
  "project": "Storage",
  "task": "data/move-backups",
  "question_id": "3f9a1c20b7de",
  "question": "How long does a restore take?",
  "record_question": "Switch the backups to the new storage?",
  "talk": "me: Is the old store kept? / team: Yes, for 30 days. / me: How long does a restore take?"
}
```

`question` is your message, `owner` is the agent it is for, `record_question` is the decision it is about, and `talk` is the end of the conversation in one line.
Exit code 0 means that the message arrived, and then it is never sent again.
After any other exit code the card says that it was not sent, and `/h` tries again with the same `question_id`, so your command can drop one it already has.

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
The answer shows in the talk within a few seconds, and when you look at another decision the line below says who answered.
It decides nothing: the choices stay as they are.
The first answer to a message stays, and a file for any other id is left alone.

### Accounts and sessions

With `accounts` the quota page (`/q`) becomes the page of your accounts: on the left what is left of each one and how many sessions use it, beside it those sessions by the name of their work.
Every mate and task then shows the account it uses.

```json
"accounts": {
  "sessions": "~/.omp/agent/sessions",
  "command": ["~/bin/switch-account"]
}
```

`sessions` is the folder with the session files of omp.
quarterdeck asks `lsof` which of them are open and reads only what was added since the last look, every `every_seconds` (20).
Sessions of other tools or other computers are not shown.

Without `command` the page only shows.
With it, `Enter` on an account opens its sessions, `Enter` on a session asks for another account, and the first row makes the account the default.
A session without a choice of its own follows the default.
Before anything changes the page lists every session that moves and waits for `y`.
You can also write it, such as `move all of shop-api to lab`, when your [`agent`](#ask-your-own-agent) knows the line `move`.

No session is restarted: it takes the new account with its next request, so the row says "moving", or "moves when it goes on" while it is idle.
"Moved" stands there only when the session itself has written down the new account.
An account that [needs a login](#log-in-again) or has no quota left cannot be picked, and its row says why.

The command gets one of these as JSON on its input:

| `do` | With | Means |
| --- | --- | --- |
| `read` | `folders` | say which accounts these folders ask for |
| `set` | `folders`, `account`, `by` | these folders use this account; an empty `account` lets them follow the default again; no `folders` changes the default |
| `undo` | | take the last change back |

`accounts` is always there: the accounts omp is signed in to, each with `id`, `provider`, `email` and `org`.
`by` is `key` or `chat`.
The answer is how it stands afterwards, by `id`: `{"default": ["<id>"], "folders": {"/home/me/shop": ["<id>"]}}`.
With another exit code nothing counts as changed, and the first line of the error output is shown.
In omp a choice is `auth.accountPolicies` in the config of the user or in `.omp/config.yml` of a folder, so sessions in one folder always move together.
The command writes that file, and it should keep a log: quarterdeck itself writes nothing.

#### Log in again

Each account of omp has a button on `/q`, with or without `accounts` in your config: press "log in", or choose the row and type `/k`.
It is loud when the login has ended or ends within five days, and quiet else.
quarterdeck runs `omp login <provider>`, which opens the page of the provider in the browser of the computer quarterdeck runs on.
The row names the address to log in with, shows the code when the page asks for one (xAI), and says how it went.
When you signed in to another account it names both, and the row keeps its old login.
The same button cancels, nothing waits longer than 10 minutes, and no login goes on after quarterdeck ends.
There is one login at a time.

Below the quota each row says when its login expires:

| The row says | Means |
| --- | --- |
| "login expires 13 Jan" | the provider named that day |
| "login expires ~13 Jan", "estimate, logged in 17 Dec" | an Anthropic login: 27 days after you logged in, because others like it stopped after 27 to 28 days |
| "login may expire any day" | that estimate is over, and the login still works |
| "logged in 94 days ago" | nothing says when it ends, as with Codex and xAI |
| "login expired 23 Dec" | omp cannot renew it any more |

The dates come from the file of omp, with the `sqlite3` program and read only.
quarterdeck asks it for the dates by name and never for a token.
Without the program or the file the button still works, and the row has no date.

| Key in `quota` | Means | Without it |
| --- | --- | --- |
| `omp_login` | the command, which gets the name of the provider as its last word; `[]` turns the button off | `["omp", "login"]` |
| `omp_db` | the file of omp with its logins | `~/.omp/agent/agent.db` |

A provider that wants a code brought back from the browser cannot be logged in to here: do that one with `omp login`.
Anthropic, Codex and xAI do not need it.

#### Presets of models

omp can keep named sets of models, its `modelPresets`.
Every session on the page shows its model, how much it thinks, and the preset it is on.
With a command under `presets` in `accounts`, `Enter` on a session also offers the presets, below the accounts:

```json
"accounts": {
  "sessions": "~/.omp/agent/sessions",
  "presets": ["~/bin/switch-preset"]
}
```

quarterdeck reads the presets with `omp config get modelPresets --json` and writes nothing.
After your `y` the command gets this as JSON on its input, and types `/modelpreset switch deep` in the terminal of that session:

```json
{"preset":"deep","session":"01a2abbf-158e","file":"/home/me/.omp/agent/sessions/shop/2026-12-24T10-00-00_01a2abbf-158e.jsonl","pid":4711,"folder":"/home/me/shop","mate":"shop-api","task":"shop-api/order-search"}
```

`mate` and `task` are left out when the folder belongs to none.
Only that session changes, also when others share its folder, and it keeps the preset when it is opened again.
A request that runs ends with the old model.
The row says "moving" until the session itself has written the new preset down.
omp also starts new sessions on the last preset that was picked; a command that does not want this puts `modelPreset` back afterwards.

### Tasks of the team

`team` lets the page of the team (`/a`) show every task of every mate, in three groups: what it does now, what waits and for whom, and what is done and safe to clear.
Without it the page has one row per mate.

```json
"team": { "command": ["/path/to/your/team-tasks"], "every_seconds": 60, "timeout_seconds": 60 }
```

quarterdeck runs the command in the background, and the screen never waits for it.
It gets `{"do":"read"}` on its input and prints:

```json
{"mates": [{"name": "shop-api", "tasks": [
  {"id": "shop-api/order-index", "title": "Smaller search index", "state": "done",
   "waits": "", "note": "Merged and live since this morning.", "at": 1790000000,
   "links": [{"label": "#207", "url": "https://git.example.com/shop/pull/207"}],
   "clear": true, "why": "merged, and the copy holds no other work"}
]}]}
```

| Field | Meaning |
|---|---|
| `state` | `doing`, `waiting`, `done` or `clearing` |
| `waits` | for whom or what a task waits: `reviewer`, `CI`, `you`; more than one with ` · ` between them |
| `clear`, `why` | whether it is safe to clear, and the reason for a yes or a no |
| `at` | when the task last changed, in seconds since 1970 |
| `old`, `down` | on a mate: when its last good answer was read, and that it never answered |

The command decides what is safe, so let it prove that: everything merged, nothing unsaved, no open question, no step left.
`/k` clears the chosen task, or on the name of a mate everything of it that is done. In the chat, "clear all that is done" does the same.
You see the names first, and only a `y` starts the command with this on its input:

```json
{"do": "clear", "tasks": ["shop-api/order-index"]}
```

quarterdeck deletes nothing itself: the command checks again, asks the mate that owns the task and prints the same list as before.
When it refuses, it writes why to its error output and ends with an exit code other than 0, and that reason is shown.
A task it calls `clearing` says so until the list no longer has it.

### Ask your own agent

With an `agent` command the team, the tasks, the quota, the dates and the work list of the live view have a box, and so has the home screen when no decision is open.
A question about a decision still goes to the agent that asks it, never to this command.
quarterdeck starts the command once for each question and gives it this as JSON on its input:

```json
{
  "section": "quota",
  "selected": { "key": "lab", "kind": "account", "title": "lab", "left_percent": 8,
    "session": { "left_percent": 64, "full_again": "2026-12-24T17:20:00+07:00" }, "week": { "left_percent": 8, "full_again": "2026-12-26T16:00:00+07:00" },
    "saved_resets": 1, "forecast": "empty in 1 h",
    "estimate": "empty in about 1 h, at the speed of the last 3 h", "runs_out": "2026-12-24T15:20:00+07:00", "full_again": "2026-12-26T16:00:00+07:00" },
  "screen": { "rows": [{ "key": "studio", "kind": "account", "title": "studio", "left_percent": 71, "saved_resets": 2 }] },
  "talk": [{ "q": "Is a saved reset left?", "a": "Saved resets: studio 2 and lab 1." }],
  "question": "How long does it last?",
  "lang": "en",
  "now": "2026-12-24T14:19:00+07:00"
}
```

`section` is `home`, `matters`, `team`, `tasks`, `quota`, `dates`, `work`, `week` or `notes`.
On `matters` the chosen row is the question that is open, or the matter when none is, and `screen` has its items, or all matters on the page of all questions.
`selected` is the chosen row and `screen` has the rows of the section, each with a `key`, a `kind`, a `title` and what the row has: `state`, `mate`, `waits`, `since`, `when`, `who`, `link`, and on a task of the team `clearable` and `why`.
The tasks send every piece of work, also what the page folds away.
An account has `session` and `week`, the two limits apart, and `left_percent` is the tightest of them; a limit the account does not have is left out.
The `title` of an account has its org too (`dana · Team-1`), and `id` tells accounts with the same `key` apart: `move` takes it in place of the `key`.
With [`accounts`](#accounts-and-sessions) the quota also has rows of the kind `session`, each with the `account` it uses.
An account also has `estimate`, a sentence that says how long it lasts at the speed of the last hours, and `runs_out`, the moment of it, when it runs out before it is full again.
`talk` is the end of the conversation in this section.

The command writes one JSON object on each line:

| Line | Means |
| --- | --- |
| `{"type":"status","text":"reading the quota"}` | what it looks at now, shown as one quiet line |
| `{"type":"text","text":"About one hour."}` | a piece of the answer; the pieces are joined as they come |
| `{"type":"action","say":"Use 1 saved reset of lab. You cannot undo this.","do":{...}}` | a proposal: the view shows `say` and waits for `y` or `n` |
| `{"type":"clear","tasks":["shop-api/order-index"]}` | a proposal to clear tasks, with the `key` of rows that have `"clearable":true`: the view lists their names, waits for `y` and runs the [`team` command](#tasks-of-the-team) |
| `{"type":"move","move":{"account":"lab","sessions":["shop"]}}` | a proposal on the page of the accounts, with the `key` of its rows: the view lists what moves, waits for `y` and runs the [`accounts` command](#accounts-and-sessions); `"default":true` in place of `sessions` changes the default |
| `{"type":"refresh","section":"quota","mark":"lab"}` | it changed something: the view reads again and marks the row with this `key` |
| `{"type":"error","text":"The quota cannot be read."}` | why it could not answer |
| `{"type":"done"}` | the end |

A line that is no such object is taken as a piece of the answer, so a command that only prints text works too.

Nothing is done by quarterdeck itself.
After `y` the command is started once more, with the same `do` and without a `question`, and does it then.
`say` is the sentence you agree to, so the command has to build it from `do` and name exactly what happens.
Whether to ask first is for the command to decide: reading should never ask, and what spends something, cannot be taken back or writes to a person always should.
The command runs with your own rights, and quarterdeck does not lock it in.

`quarterdeck fake-agent` is such a command with invented answers: it reads nothing but the request.
`quarterdeck watch --demo` uses it, so you can try the box at once: open the quota with `/q` and type `how long does it last?` or `use a reset for me`.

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
  "about": "Every night an agent saves a copy of all shop data in the old storage for $80 a month. Last week we restored 40 orders from the new storage. All of them were correct.",
  "needs": "The agent may not change a paid contract by itself.",
  "wait": "You pay for both storages until you decide. The old contract renews on the 31st.",
  "because": "The restore test passed, and it halves the price from the first day.",
  "unsure": "Nobody measured how long a full restore takes at noon.",
  "options": [
    {
      "label": "Switch", "recommended": true, "reply": "switch",
      "does": "The agent points tonight's copy at the new storage and tells you in the morning.",
      "gain": "Half the price", "lose": "The old storage goes away after 30 days", "undo": "Easy for 30 days: one setting",
      "flow": ["App", "Nightly copy", "New store"], "end": { "text": "Half the price", "tone": "good" }
    },
    {
      "label": "Not now", "reply": "not now",
      "does": "Nothing changes. The agent asks again in a week.",
      "gain": "One more week to watch the new storage", "lose": "You pay for both", "undo": "Nothing to undo",
      "flow": ["App", "Nightly copy", "Both stores"], "end": { "text": "You pay for both", "tone": "warn" }
    }
  ],
  "now": ["App", "Nightly copy", "Old store"],
  "link": "https://git.example.com/data/pull/91"
}
```

Only `id` is required: it is `asks[].id` of `quarterdeck --json`.
`project` says what the decision is about and stands first on the card, `topic` names it in two or three words.
Without `project` the names under `projects` in the config come next: for the start of the task id, for the repo, then for the agent.
After them it is the plain `repo` of the backlog row or the `project` of the task's meta file.
When none of them names it, the card says "project unknown", never a guess.
The name of the file does not matter, as long as it ends with `.json`.
The words of the card replace those of the record, and the full record stays one key away.

### Writing rules

All text on the screen follows one set of rules, made from ASD-STE100 Simplified Technical English and used in the same way for Vietnamese.
`quarterdeck rules` prints them with the list of words to use.
Give them to every agent that writes a card, a matter or a work file, so that there is one copy and not one in each prompt.
In short: the result or the needed action comes first, one sentence has one idea, and one word has one meaning.
`quarterdeck rules --json` has the same as `text`, with the limits as numbers: `sentence` (25 words), `step` (20 words) and `sentences` (3 for one item).
A quoted passage counts as one word, because the words of other people stay as they are.

`quarterdeck card check` measures these limits, and the built-in prompts that answer a question or write a card again ask once more when an answer breaks them.

### Fields of a card

Write a card as if you ask your manager: everything needed to decide, in full sentences and plain words.

| field | what it says | length |
| --- | --- | --- |
| `question` | what to decide | up to 110 characters |
| `about` | what the thing is, how it is today, one real example | 1 to 3 sentences |
| `needs` | why the person has to decide and not the agent | 1 or 2 sentences |
| `wait` | what happens without a decision, with the date if there is one | up to 3 sentences |
| `because` | why the recommended choice is recommended | 1 or 2 sentences |
| `unsure` | what was not checked, may be left out | up to 3 sentences |
| `does` of an option | what happens right after it is picked, and who does it | up to 3 sentences of 20 words |
| `gain`, `lose`, `undo` of an option | what it gives, what it costs, whether you can undo it | up to 90 characters |

A sentence has up to 25 words.
The card shows all of it, and scrolls with the wheel, `PgUp`, `PgDn` and the space bar when it is higher than the screen.
With two or more options `quarterdeck card check` wants `about`, `wait`, and `gain` and `lose` of every option, and `because` when one is recommended.
An older card with only `why` still works and says that background is missing.

The flows compare the choices, so the reader sees what each one leads to:

- `flow` of an option has 2 to 5 short steps, up to 16 characters each.
  Give it to every option or to none.
- `end` is how that choice ends, in up to 22 characters, and its `tone` is `good`, `warn` or `bad`.
- `now` is how it runs today, with 1 to 5 steps, and may be left out.
- `facts` on the card names up to three things the choices are compared by, such as `["Cost", "Time", "Risk"]`.
  Each option then has its own `facts` with one short value for each of them, such as `["40 $", "1 night", "low"]`.
  Values that are the same for every choice are drawn quietly.

Write the same step with the same words in every flow: what they share is drawn quietly, and what differs is lit.

To ask something again after it was answered, change the `question`; new words around the same question do not bring it back.
A card that was sent back with `w` returns as soon as anything on it changes.

A card without flows can have a picture instead:

```json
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
```

It has one of three kinds:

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

`quarterdeck card check *.json` names mistakes, texts that are too long for a phone, and choices without a flow.
A picture or a flow with a mistake is left out and the words stay.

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
    { "id": "restore", "title": "Trial restore", "state": "done", "at": "2026-12-23", "unread": true,
      "ask": "Can we really restore from the new storage?", "news": ["Yes, a full restore took 40 minutes."] },
    { "title": "Product photos", "state": "others", "waits": "client", "at": "2026-12-21" },
    { "title": "Sign the contract", "state": "you", "act": "sign page 3 and send it back", "date": "2026-12-29T17:00" },
    { "title": "Ship the cart", "state": "you", "card": "shop/cart" },
    { "id": "photo", "title": "Which photo opens the page?", "state": "you", "why": "The page is ready.",
      "options": [
        { "label": "The bread", "reply": "use the bread", "recommended": true },
        { "label": "The bakers", "reply": "use the bakers" }
      ] }
  ]
}
```

`state` is `done`, `running`, `you`, `others` or `planned`.
Work with the state `you` waits for you, in one list with the decisions.
`act` says what you have to do, and `date` until when.
`card` names the decision that stands for it (`asks[].id` of `quarterdeck --json`), so that nothing waits twice.
`about`, `needs`, `wait`, `because`, `unsure`, `why`, `now`, `facts` and `options` are the fields of a [decision card](#decision-cards), and `quarterdeck card check` reads a work file too.
Your pick goes the same way as an answer to the first mate.
Without options there are two that always work: done, and tomorrow, which hides it until 08:00 unless it is due before that.
`unread` with one to four short lines in `news` is an answer for you, on work in any state: it stands in a second, quiet part of the list and is not counted as a decision.
`ask` is your question, shown above it.
`Enter` or `1` marks it as read, on this computer only, and new words in `news` bring it back.
Give work an `id` when its title may change: the answer and the talk belong to the id.
`mate` on a piece of work names the mate that does it, for the tasks of each mate; work without it belongs to the first one.
`checked` is when somebody last looked, for the whole file or for one piece of work.

A day of the month in the live view counts a date, a piece of work with a `date` and a decision with a day as open until it is done.
A date you mark as done is kept with the minute you did it.
Work with the state `done` stands on the day of its `at`, and what an agent reports as finished on the day it said so.
quarterdeck never makes up when something was done: what has no such time is not on a day.

### Your own calendar

`calendar` puts the events of a calendar of yours on the days of the dates page.
quarterdeck only reads them: it has no code for any calendar, the command is yours.

```json
"calendar": { "command": ["/path/to/your/calendar-events"], "every_seconds": 300, "timeout_seconds": 10 }
```

quarterdeck runs the command in the background, and the screen never waits for it.
It keeps the last answer until the next one, and says so in the list of sources when the command fails or is too slow.
The command gets the days that are asked for on its input, from the month before this one to three months ahead:

```json
{ "from": "2026-11-01T00:00:00+07:00", "to": "2027-04-01T00:00:00+07:00" }
```

and prints:

```json
{
  "events": [
    { "title": "Dentist", "start": "2026-12-25T15:30:00+07:00", "end": "2026-12-25T16:15:00+07:00", "calendar": "Home" },
    { "title": "Winter market", "start": "2026-12-23", "end": "2026-12-25", "all_day": true, "calendar": "Home" }
  ]
}
```

`start` is a time with its zone, a time without one (then it is the zone of this computer), or a day alone for an event of the whole day.
`end` of such an event is its last day.
`end`, `all_day` and `calendar` may be left out.
An event has no done or open: it has passed, it runs now, or it comes.
Days outside what was read say so instead of looking empty.

## The log of subjects

A work file is written again each time. A log only grows, so it also knows what was before.
`subjects` in the config names a file with one JSON object per line, and your first mate adds a line when something is said about a subject:

```json
{"subject":"plan","project":"Shop","kind":"ask","title":"Which plan do we take?","body":"Plan A is ready today.\nPlan B is cheaper.","next":"start the plan you pick","holder":"you","until":"2026-12-24T17:00:00+07:00","at":"2026-12-24T14:19:00+07:00"}
{"subject":"plan","kind":"note","body":"Plan A it is.","holder":"first mate","at":"2026-12-24T14:25:00+07:00"}
{"subject":"plan","kind":"result","title":"Plan A runs","body":"All tests are green.","holder":"you","proof":["https://git.example.com/shop/pull/12"],"at":"2026-12-24T16:02:00+07:00"}
```

| Field | What it is |
| --- | --- |
| `subject` | the id, up to 80 letters. The `id` of a row in the work file is the same subject, and then the log is used |
| `kind` | `ask`: you decide. `result`: an answer for you to read. `note`: only history, and it closes an open `ask` |
| `title`, `project` | what the list shows |
| `body` | up to four short lines |
| `mine` | your own question, in front of the answer |
| `now`, `next` | how it stands, and what comes after |
| `holder` | who has to act: `you`, an agent, or somebody else |
| `until` | when an `ask` is due |
| `proof` | links. The first one is shown, and it may be a page on your own computer |
| `options`, `card` | the choices of an `ask`, or the decision that stands for it, as in the work file |
| `urgent` | `true` when something is broken and cannot wait |
| `at` | when it was said |

A line only needs `subject`, `kind`, `at` and what changed; `null` takes a value away.
An `ask` with `options` also takes `about`, `needs`, `wait`, `because` and `unsure` of a [decision card](#decision-cards).
They, `body`, `mine`, `until`, `options`, `card` and `urgent` belong to one `ask` or `result` and are gone with the next one.
A new `result` takes the place of the one you did not read, and the older one is under it as history.
A line that is not sound is left out, and the first line of the live view says so.

Your reply goes to `deliver` with the id of the subject as `task`.

Only two things make `watch` ring the bell of the terminal: something `urgent`, and a decision that is due within two hours.
It rings once for each and never opens another card by itself.

## Where the data comes from

Each source is optional and has its own time limit.
When one is missing or slow, quarterdeck says so and the rest keeps working.

| Source | What it adds | How it is read | How often |
| --- | --- | --- | --- |
| [firstmate](https://github.com/kunchenguid/firstmate) homes | agents, tasks, decisions, effectiveness | files in the home, read only | 3 seconds |
| Rex | whether a terminal is really working | `rex` command | 3 minutes |
| `omp usage` and `quota-axi` | quota, saved resets and when they end | both commands, merged | 5 minutes |
| omp session files | which session uses which account | `lsof` and the new lines of the open files | 20 seconds |
| [Lavish](https://github.com/kunchenguid/lavish-axi) boards | comments that no agent has read | `lavish-axi` command | 1 minute |
| [cards](#decision-cards) and [work](#dates-and-work) | plain words, pictures, dates, what is done | files, read only | 3 seconds |
| [matters](#matters) | what you follow over days | your file when it changes, or your command | 3 seconds, or 1 minute |
| [calendar](#your-own-calendar) | the events of your own calendar | your command, read only | 5 minutes |

Status sentences are made by fixed rules, not by a model.
When a record has no options, the card shows the plain question and the full record on demand.
quarterdeck never makes up options.

## What it never does

- It never writes to a firstmate home and never starts, stops or steers an agent.
- It never uses a saved reset and never signs out, and it only starts [a login](#log-in-again) when you press its button.
  It never reads a token.
  Which account a session uses changes only after your `y`, through the [`accounts` command](#accounts-and-sessions) you configured.
- It never clears a task itself: the [`team` command](#tasks-of-the-team) you configured is asked to, only for tasks it called safe, and only after your `y`.
- It never listens on the network: `serve` and `watch` open a port on 127.0.0.1 only, with a check of the host, the origin and a fresh token on every change.
- It never prints a control code from a record: colors, cursor moves and links that hide in the text of an agent are removed.
- It never sends a reply or calls a model unless you configured the command for it.
- It never loads anything from another server: no fonts, no scripts, no tracking.

It keeps a few small files in `~/.local/state/quarterdeck`: the last snapshot, what you answered and saw, your pins and what you marked as done, your own dates, the widths of the three parts, whether you used the round button, and which process keeps the answers.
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

`quarterdeck` takes 13 ms next to a running `serve` or with a recent snapshot (median of 50 and of 20 runs).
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
