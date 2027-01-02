# Ask anywhere: the terminal view with an agent in every section

This page is the design of `quarterdeck watch`.
It covers four things: one way to type, the decision as a chat, the agent in every section, and the tasks of each mate.
The web page is not part of it.
The drawings show the idea; the pictures the tests keep are in `internal/watch/testdata`.

## One way to type

The box at the bottom is always there.
A letter goes into the box, on every screen.
Nothing has to be opened first.
On the home screen the box writes to the mate that asks the open decision.
In a section, and on a home screen without a decision, it writes to the agent of the person.

| Key | Box is empty | Box has text |
| --- | --- | --- |
| `1`-`9` | take that choice of the open decision | text |
| `⏎` | take the choice shown with Tab, or open the chosen row | send |
| `←` `→` | another decision, or another section | move in the text |
| `↑` `↓` | choose a row | move in the text |
| `Tab` | look at the next choice, or the next section | - |
| `⌫` | take the last answer back | delete |
| `/` | the commands | text |
| `y` `n` | yes or no, while the agent waits for it | text |
| `Esc` | close what is open | stop writing, then clear |

`/` then one key runs a command: `/s` all questions, `/j` rows whose day has passed, `/t` tasks, `/a` team, `/q` quota, `/d` dates, `/l` work list, `/n` week, `/i` notes, `/c` decide in own words, `/x` skip, `/w` write again, `/0` later, `/v` details, `/z` undo, `/g` colours, `/r` read again.
The list of them is on the screen while `/` waits, and `?` shows all keys.
A choice taken by mistake while writing goes back by itself: a letter right after the digit takes the answer back and both go into the box.

## A decision is a chat

```
 quarterdeck   ◆ Nhà 3    Đội    Việc    Quota    Lịch    Sổ                 14:19

   ◆ dana · đợi 2 giờ                                                   1 / 3
   ▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄▄
     Tiệm bánh · báo giá
     Gửi báo giá cho Dana hôm nay?
     Dana chờ từ thứ hai. Bản nháp đã xong.              /v chi tiết
   ▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀
     1 Gửi ngay  nên chọn          2 Chờ ảnh
     ╭──────────────╮              ╭──────────────╮
     │  Bản nháp    │              │  Bản nháp    │     the same step, the same row
     ╰──────┬───────╯              ╰──────┬───────╯
     ┏━━━━━━▾━━━━━━━┓              ┏━━━━━━▾━━━━━━━┓
     ┃  Gửi hôm nay ┃              ┃  Chờ 3 ngày  ┃     only what differs is bright
     ┗━━━━━━━━━━━━━━┛              ┗━━━━━━━━━━━━━━┛
      ✓ Dana trả lời sớm            ▲ Có thể mất khách

     Chi phí      0 đ                    0 đ             at most three facts,
     Thời gian  hôm nay                +3 ngày           each value under its lane
     Rủi ro      thấp                    vừa

     1  Gửi ngay    Dana xem trước cuối tuần
     2  Chờ ảnh     Đẹp hơn, chậm ba ngày
                                        Dana cần trước ngày nào?   the person
   dana · 14:20
   Trước chủ nhật. Cô ấy đi vắng từ thứ hai.                       the mate
   ╭ Nhắn dana ─────────────────────────────────────────────────────────╮
   │ ▏                                                                  │
   ╰──────────────────────────────────────────── 1-9 chọn · ⏎ gửi · / lệnh ╯
```

The mate speaks first: the project, the question, one line why.
The rest of the story is one key away.
The facts stand under the lanes when the lanes stand side by side, and as a small table of their own on a narrow screen.
A value that is the same for every choice is grey, so only the difference is read.
After a choice one line says what was taken, with the seconds left to take it back, and the next decision comes in.
When the mate sends a new flow or other choices, the same message changes in place.
A question about a decision still goes to the mate that owns it.

## The agent in every section

```
 ╭ Quota ─────────────────────────────────────╮ ╭ Hỏi về studio ─────────────╮
 │                                            │ │           bao lâu nữa hết? │
 │ ▎studio   ■■■■■■■■□□□□□□   42%   hết 3 giờ │ │                            │
 │           ■ 1 lần reset, hết hạn thứ sáu   │ │ ◌ đang xem 12 giờ qua      │
 │  lab      ■■■■■■■■■■■■■□   91%            │ │ Khoảng 3 giờ nữa, với tốc  │
 │                                            │ │ độ của sáng nay.           │
 │                                            │ │                            │
 │                                            │ │ ▲ Dùng 1 lần reset đã      │
 │                                            │ │   lưu của studio?          │
 │                                            │ │   y có     n không         │
 │                                            │ │ ╭──────────────────────╮   │
 │                                            │ │ │ ▏                    │   │
 ╰────────────────────────────────────────────╯ ╰─╰──────────────────────╯───╯
```

Every section has the same box: home, team, tasks, quota, dates and work list.
What is typed goes to the agent with the name of the section, the chosen row, and what is on the screen.
The answer comes in piece by piece beside the section from 118 columns on, and under it when the window is narrower.
Without an `agent` command the sections have no box, and a letter says so in one line.
While it works, one quiet line says what it looks at.
When it changed something, the section is read again at once and the changed row is marked for a moment.
Reading never asks.
What cannot be taken back, or spends something, shows one line that names exactly what happens, and waits for `y` or `n`.

### The command

One config key, `agent`, names a command.
It gets one JSON object on stdin and writes JSON lines.

```
stdin   {"section":"quota","selected":{"key":"studio",...},"screen":{...},
         "talk":[{"q":"...","a":"..."}],"question":"bao lâu nữa hết?","lang":"vi","now":"..."}

stdout  {"type":"status","text":"đang xem quota"}
        {"type":"text","text":"Khoảng 6 giờ nữa, "}
        {"type":"text","text":"theo tốc độ 3 giờ qua. Đầy lại T7 16:00."}
        {"type":"action","say":"Dùng 1 lần reset đã lưu của studio","do":{...}}
        {"type":"refresh","section":"quota","mark":"studio"}
        {"type":"done"}
```

An `action` is only a proposal.
After `y` the command runs once more, with the same `do` and no question, and does it.
The sentence in `say` is the one the person agrees to, so the command builds it from `do` and not from a guess.
A command that does something at once, such as moving a date, says so with `refresh` and the key of the row.
"How long does it last?" gets a time.
quarterdeck notes what every account has left each ten minutes and keeps twelve hours of it.
From the last three hours, or more when little went in those, it works out when the account is empty.
The row of the account shows it ("cạn trong 6 giờ") in place of "sắp cạn", and the agent gets it as `estimate` and `runs_out`.
With fewer than two readings half an hour apart it says that it needs about one more hour.
`quarterdeck fake-agent` is a small agent with invented answers, for a first try and for the tests.
`--demo` uses it.
The whole protocol is in the README, under "Ask your own agent".

## The tasks of each mate

`/t` opens it.

```
 ╭ Việc ─────────────────────────────────── esc đóng ╮   Việc đang chọn ─────────
 │ first mate ───────────────────── ● 2   ◆ 1   ✓ 3  │   Trang đặt bánh
 │▎ đang làm   ● Trang đặt bánh             Cửa hàng │   ● đang làm · 2 giờ
 │             ● Ảnh sản phẩm               Cửa hàng │   first mate
 │  đợi bạn    ◆ Gửi báo giá cho Dana?   đợi 2 giờ   │
 │  hôm nay    ✓ Sửa lỗi giỏ hàng              09:12 │   lời cuối đang ghép giỏ hàng
 │             ○ đang đợi 2  ·  sắp làm 1            │            vào trang
 │                                                   │   liên kết ↗ example.com/pr/12
 │ kho ──────────────────────────── ✕ 1              │
 │  kẹt        ✕ Chuyển bản sao lưu  chờ quyền · 3 ngày │
 ╰───────────────────────────────────────────────────╯
```

One group for each mate, the first mate too.
At rest a group is short: what truly runs now, what is stuck, what waits for the person, and what was finished today or this week.
Each of these shows three rows at most, and "+N" for the rest.
What is only parked, or waits for somebody else, is not "in progress": it is one folded line, "đang đợi N", and what comes next stands beside it.
The mate that needs the person comes first, then the one with the most that runs.
`⏎` or `→` opens one mate with every row; `←` or `Esc` goes back to all of them.
In the open mate `⏎` opens the decision or the link of the row.
From 118 columns on, the right side says what the chosen row is about before the first question: its state and how long, what it waits for, its last words, and its link.
The box under it asks about that row.
The rows come from the work file and from the backlog and the status of each mate.
A row of the work file may name its mate with `"mate"`; one without belongs to the first mate.
For a mate the work file names, its rows are the group; for the others, their own backlog is.

## Limits

- No new dependency.
- Vietnamese with all its marks.
- One colour for what needs the person; the rest is grey.
- 45 to 200 columns, dark and light, mouse and wheel.
- First picture within 100 ms, a key on the screen within 30 ms.
