package deck

import (
	"regexp"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

const boardDays = 7 // what was done longer ago is not on the board

// board lists the work of every mate as its own backlog has it: what is in
// flight, what waits for the person, what is planned, and what was done in the
// last days. open are the tasks with a decision.
func (b *builder) board(open map[string]bool) {
	from := b.Now - boardDays*day
	live := map[string]*model.Task{}
	for i := range b.snap.Tasks {
		live[b.snap.Tasks[i].ID] = &b.snap.Tasks[i]
	}
	for _, h := range b.Homes {
		lane := model.Lane{Mate: h.Name, Rows: []model.Piece{}}
		for _, t := range h.Tasks {
			id := h.Name + "/" + t.ID
			p := model.Piece{Key: id, Title: b.title(t), Since: t.Since}
			if p.Since == 0 && len(t.Lines) > 0 {
				p.Since = t.Lines[0].At
			}
			m := live[id]
			switch {
			case t.Section == "done" || m != nil && m.State == model.Done:
				p.State, p.At = model.Done, t.Ended
				for _, l := range t.Lines { // the status knows the hour, the backlog only the day
					if l.State() == model.Done && l.At > p.At {
						p.At = l.At
					}
				}
				if p.At < from {
					continue
				}
			case open[id]:
				p.State = model.You
			case m != nil:
				p.State, p.At = m.State, m.At
			case t.Section == "queued":
				p.State = model.Planned
			case t.Section == "flight":
				p.State = model.Wait
			default:
				continue // files of a task the backlog does not know
			}
			lane.Rows = append(lane.Rows, p)
		}
		b.snap.Board = append(b.snap.Board, lane)
	}
}

var (
	linkRe = regexp.MustCompile(`https?://\S+`)
	fileRe = regexp.MustCompile(`(?:^|\s)[\w.-]+(?:/[\w.-]+)+\.\w{1,5}\b`)
)

// title is what a row of the board says: the name the config gives the task,
// else the title of the backlog without its links and files.
func (b *builder) title(t *source.Task) string {
	if n := b.Config.Names[t.ID]; n != "" {
		return n
	}
	s := fileRe.ReplaceAllString(linkRe.ReplaceAllString(t.Title, ""), "")
	s = strings.TrimRight(strings.Join(strings.Fields(s), " "), " :,;-")
	if s == "" {
		s = words.Capital(strings.NewReplacer("-", " ", "_", " ").Replace(t.ID))
	}
	return cell.Cut(words.Upper(s), 90)
}
