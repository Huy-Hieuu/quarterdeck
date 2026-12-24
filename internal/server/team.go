package server

import (
	"context"
	"encoding/json"
	"log"
	"slices"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/say"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
)

// A message goes to the agent that owns the decision, once. Its answer comes
// back as a file with the id of the message as its name.

const (
	teamEvery = 3 * time.Second // looks for the answers
	maxReply  = 64 << 10
)

// outgoing is a message for the forward command. ask.Thread holds what was said
// before it.
type outgoing struct {
	ask  model.Ask
	turn model.Turn
}

// handOn marks a message as on its way to the agent. It must be called with
// the lock held. When it returns true, pass has to follow.
func (h *Hub) handOn(t *model.Turn) bool {
	if h.fwd == nil || t.ID == "" {
		return false
	}
	if h.closing {
		t.On = "failed"
		return false
	}
	t.On = "sending"
	h.sending++
	h.sent.Add(1)
	return true
}

// pass puts a message in the line. They leave one after the other, in the order
// they were written. It must be called with the lock held.
func (h *Hub) pass(a model.Ask, t model.Turn) {
	h.line = append(h.line, outgoing{a, t})
	if h.passing {
		return
	}
	h.passing = true
	go func() {
		for {
			h.mu.Lock()
			if len(h.line) == 0 {
				h.passing = false
				h.mu.Unlock()
				return
			}
			next := h.line[0]
			h.line = h.line[1:]
			h.mu.Unlock()
			h.forward(next.ask, next.turn)
		}
	}()
}

// forward runs the command.
func (h *Hub) forward(a model.Ask, t model.Turn) {
	defer h.sent.Done()
	talk := say.In(h.cfg.Lang).Talk(append(slices.Clone(a.Thread), t))
	on := "sent"
	// Like a reply, it is never stopped half way.
	if err := h.fwd.Forward(context.WithoutCancel(h.ctx), a, t, talk); err != nil {
		log.Print("forward: ", err)
		on = "failed"
	}
	h.mu.Lock()
	h.sending--
	h.turn(a.ID, t.ID, func(x *model.Turn) { x.On = on })
	h.persist()
	h.mu.Unlock()
	h.Publish()
}

// forwardAgain sends a message that did not leave. One that has left does not
// leave a second time.
func (h *Hub) forwardAgain(id, turn string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	a, ok := h.find(id)
	list := h.state.Threads[id]
	i := slices.IndexFunc(list, func(t model.Turn) bool { return t.ID == turn })
	if !ok || i < 0 || list[i].Wait || list[i].Team != "" || list[i].On != "" && list[i].On != "failed" {
		return false
	}
	t := list[i]
	if !h.handOn(&t) {
		return false
	}
	if t.Err == "off" {
		t.Err = ""
	}
	h.turn(id, turn, func(x *model.Turn) { *x = t })
	h.persist()
	a.Thread = list[:i]
	h.pass(a, t)
	return true
}

// waitForTeam looks for answers until ctx ends.
func (h *Hub) waitForTeam(ctx context.Context) {
	if h.replies() == nil {
		return
	}
	tick := time.NewTicker(teamEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		h.mu.Lock()
		news := !h.closed && h.collect()
		h.mu.Unlock()
		if news {
			h.Publish()
		}
	}
}

// replies is where the answers are read from: the folder, or the demo itself.
func (h *Hub) replies() func(question string) (text, from string, at int64) {
	if h.cfg.Replies != "" {
		return func(question string) (string, string, int64) { return readReply(h.cfg.Replies, question) }
	}
	if f, ok := h.fwd.(interface {
		Reply(question string) (text, from string, at int64)
	}); ok {
		return f.Reply
	}
	return nil
}

// collect takes the answers that have come. It looks only for the questions it
// sent, so other files in the folder do nothing. The first answer stays. It
// must be called with the lock held.
func (h *Hub) collect() (news bool) {
	read := h.replies()
	if read == nil {
		return false
	}
	now := h.now().Unix()
	for id, list := range h.state.Threads {
		for _, t := range list {
			if t.On == "" || t.Team != "" {
				continue
			}
			text, from, at := read(t.ID)
			if text == "" {
				continue
			}
			if at < t.At || at > now {
				at = now
			}
			h.turn(id, t.ID, func(x *model.Turn) { x.Team, x.TeamSrc, x.TeamAt = text, from, at })
			news = true
		}
	}
	if news {
		h.persist()
	}
	return news
}

// readReply reads the answer to a question. The text is empty while there is
// none and when the file cannot be used. Other programs write these files, so
// they are treated like records.
func readReply(dir, question string) (text, from string, at int64) {
	b, err := source.ReadInside(dir, question+".json", maxReply)
	if err != nil {
		return "", "", 0
	}
	var v struct {
		Question string `json:"question_id"`
		Answer   string `json:"answer"`
		Source   string `json:"source"`
		At       any    `json:"at"`
	}
	if json.Unmarshal(b, &v) != nil || v.Question != question {
		return "", "", 0
	}
	switch x := v.At.(type) {
	case float64:
		at = int64(x)
	case string:
		if t, err := time.Parse(time.RFC3339, x); err == nil {
			at = t.Unix()
		}
	}
	return cell.Cut(cell.Clean(v.Answer), 1200), cell.Cut(cell.Clean(v.Source), 160), at
}

// seen notes that the person had the answers about a decision on the screen.
func (h *Hub) seen(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	any := false
	for _, t := range h.state.Threads[id] {
		if t.Team != "" && !t.Seen {
			h.turn(id, t.ID, func(x *model.Turn) { x.Seen = true })
			any = true
		}
	}
	if any {
		h.persist()
	}
	return any
}
