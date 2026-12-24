package watch

import (
	"os"
	"strconv"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/screen"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
)

const (
	twoColumns = 110 // from this width the fleet stands next to the decisions
	widest     = 190
)

type lines = []cell.Line

func size() (cols, rows int) {
	cols, rows = tty.Size(os.Stdout)
	if cols <= 0 || rows <= 0 {
		return 80, 24
	}
	return cols, rows
}

func (u *ui) screenRows() int { _, rows := size(); return rows }

func (u *ui) draw() error {
	cols, rows := size()
	frame, row, col := u.frame(cols, rows)
	return u.screen.Draw(cols, rows, frame, row, col)
}

// frame lays out the whole screen: the state in the first row, the text field
// or a message and the keys in the last two, the rest between them.
func (u *ui) frame(cols, rows int) (out lines, row, col int) {
	out, row = make(lines, 0, rows), -1
	foot, footCol := u.foot(min(cols, widest))
	if u.snap == nil {
		out = append(out, cell.Line{cell.T(cell.Dim, u.words.T("reading", "n", "firstmate"))})
	} else {
		out = u.body(out, cols, rows-len(foot))
	}
	for len(out) < rows-len(foot) {
		out = append(out, nil)
	}
	if at := rows - len(foot); at < len(out) {
		out = out[:max(at, 0)]
	}
	if footCol >= 0 {
		row = len(out)
	}
	return append(out, foot...), row, footCol
}

func (u *ui) body(out lines, cols, rows int) lines {
	width := min(cols, widest)
	if cols < twoColumns {
		width = min(cols, screen.Widest)
	}
	v := screen.New(u.snap, width, u.now().Unix())
	out = append(out, v.Header())
	if !u.online {
		out = append(out, cell.Line{cell.T(cell.Bad, "✕", u.words.T("offline"))})
	}
	if down := v.Down(); down != nil {
		out = append(out, down)
	}
	out = append(out, nil)
	room := max(rows-len(out), 1)
	if cols < twoColumns {
		doc, from, to := u.decisions(v)
		if len(doc) > 0 {
			doc = append(doc, nil)
		}
		doc = append(doc, fleet(v, 1<<30, 1<<30, 1<<30)...)
		return append(out, u.window(doc, from, to, room, width)...)
	}
	left, right := v.At(width*6/10-2), v.At(width-width*6/10-1)
	doc, from, to := u.decisions(left)
	doc = u.window(doc, from, to, room, left.Width)
	side := fleet(right, 1<<30, 1<<30, 1<<30)
	if len(side) > room {
		side = fleet(right, max(room/6, 2), max(room/3, 3), max(room/4, 2))
	}
	for i := range min(max(len(doc), len(side)), room) {
		var l, r cell.Line
		if i < len(doc) {
			l = doc[i]
		}
		if i < len(side) {
			r = side[i]
		}
		out = append(out, append(append(l.Pad(left.Width), cell.Gap(3)), r...))
	}
	return out
}

// fleet is everything that is not a decision.
func fleet(v *screen.View, stuck, agents, accounts int) (out lines) {
	for _, part := range []lines{v.Stuck(stuck), v.Fleet(agents), v.Quota(accounts)} {
		if len(part) > 0 && len(out) > 0 {
			out = append(out, nil)
		}
		out = append(out, part...)
	}
	return out
}

// decisions lists them with the current one open, and says where that one is.
func (u *ui) decisions(v *screen.View) (out lines, from, to int) {
	cur := u.current()
	folded := map[string]int{}
	for _, a := range u.shown() {
		if a != cur {
			out = append(out, v.Row(cell.Line{cell.Gap(2)}, a))
			continue
		}
		if len(out) > 0 {
			out = append(out, nil)
		}
		from = len(out)
		body := v.At(v.Width - 2).Card(a)
		if q := u.asked[a.ID]; q != "" {
			body = append(body, nil, cell.Line{cell.T(cell.Dim, "?", q)}.Cut(v.Width-2), cell.Line{cell.Gap(2), cell.T(cell.Dim, u.words.T("thinking")+"…")})
		}
		for i, l := range body {
			lead := cell.Line{cell.Gap(2)}
			if i == 0 {
				lead = cell.Line{cell.T(cell.You, "›"), cell.Gap(1)}
			}
			out = append(out, append(lead, l...))
		}
		to = len(out)
		out = append(out, nil)
	}
	for i := range v.Asks {
		if f := v.Asks[i].Fold; !u.all && v.Asks[i].Open() {
			folded[f]++
		}
	}
	delete(folded, "")
	if more := v.Folded(folded); more != nil {
		out = append(out, append(cell.Line{cell.Gap(2)}, more...).Cut(v.Width))
	}
	for len(out) > 0 && len(out[len(out)-1]) == 0 {
		out = out[:len(out)-1]
	}
	return out, from, to
}

// window cuts the part of doc that has room and keeps the open card in it.
func (u *ui) window(doc lines, from, to, room, width int) lines {
	if !u.free {
		if to-from > room || u.scroll > from {
			u.scroll = from
		} else if u.scroll < to-room {
			u.scroll = to - room
		}
	}
	u.scroll = max(min(u.scroll, len(doc)-room), 0)
	doc = doc[u.scroll:]
	if len(doc) <= room || room < 2 {
		return doc[:min(len(doc), room)]
	}
	below := cell.Line{cell.Gap(2), cell.T(cell.Dim, "↓", u.words.T("linesBelow", "n", strconv.Itoa(len(doc)-room+1)), "("+u.words.T("keysScroll")+")")}
	return append(append(make(lines, 0, room), doc[:room-1]...), below.Cut(width))
}

// foot is the text field or a message, and the keys. The column is the one of
// the cursor in the first row, -1 without a field.
func (u *ui) foot(width int) (lines, int) {
	w := u.words
	if !u.typing {
		return lines{cell.Line{cell.T(cell.Bold, u.toast)}.Cut(width), u.hints(width)}, -1
	}
	word := "yourReply"
	if u.snap.Can.Ask && u.prefix == "" && !u.confirm {
		word = "ask"
	}
	start := cell.Line{cell.T(cell.Bold, w.T(word)+":", u.prefix)}.Cut(width / 2)
	start = append(start, cell.Gap(1))
	if u.confirm {
		hint := "confirmCopy"
		if u.snap.Can.Deliver {
			hint = "confirmReply"
		}
		return lines{append(start, cell.T(cell.Plain, u.field.String())).Cut(width), cell.Line{cell.Typed(cell.Dim, w.T(hint))}.Cut(width)}, -1
	}
	text, at := u.field.show(width - start.Width() - 1)
	hint := w.T("thenEnter")
	if u.prefix == "" && !u.snap.Can.Ask {
		hint = w.T("replyHint")
	}
	return lines{append(start, cell.Typed(cell.Plain, text)), cell.Line{cell.Typed(cell.Dim, hint+"   Esc: "+w.T("drop"))}.Cut(width)}, start.Width() + at
}

// hints names the keys that do something now. The way out always has room.
func (u *ui) hints(width int) cell.Line {
	w := u.words
	quit := cell.Line{cell.T(cell.Bold, "q"), cell.Gap(1), cell.T(cell.Dim, w.T("keysQuit"))}
	var l cell.Line
	add := func(key, word string) {
		part := cell.Line{cell.T(cell.Bold, key), cell.Gap(1), cell.T(cell.Dim, w.T(word)), cell.Gap(3)}
		if l.Width()+part.Width()+quit.Width() <= width {
			l = append(l, part...)
		}
	}
	a := u.current()
	if a != nil {
		if len(a.Options) > 0 {
			add("1-"+strconv.Itoa(min(len(a.Options), 9)), "keysPick")
		}
		if len(u.pending()) > 1 {
			add("j k", "keysMove")
		}
		if u.snap.Can.Ask {
			add("/", "keysAsk")
		} else {
			add("/", "keysReply")
		}
	}
	if len(u.past) > 0 {
		add("z", "keysUndo")
	}
	if u.snap != nil {
		for i := range u.snap.Asks {
			if x := &u.snap.Asks[i]; u.all || x.Fold != "" && x.Fold != "closed" && x.Fold != "answered" && x.Open() {
				add("m", "keysAll")
				break
			}
		}
	}
	l = append(l, quit...)
	if web := (cell.Line{cell.Gap(1), cell.T(cell.Dim, "("+w.T("keysWeb")+")")}); l.Width()+web.Width() <= width {
		l = append(l, web...)
	}
	return l.Cut(width)
}
