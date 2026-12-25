package source

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// crewDo is what the team command gets on its standard input.
type crewDo struct {
	Do    string   `json:"do"` // read or clear
	Tasks []string `json:"tasks,omitempty"`
}

// Team runs the team command. With tasks it asks for them to be cleared. It
// answers with the tasks of every mate as they are after that.
func Team(ctx context.Context, argv, tasks []string, timeout time.Duration) ([]model.Crew, error) {
	do := crewDo{"read", nil}
	if len(tasks) > 0 {
		do = crewDo{"clear", tasks}
	}
	in, err := json.Marshal(do)
	if err != nil {
		return nil, err
	}
	b, err := Run(ctx, argv, string(in), timeout, 0)
	if err != nil {
		var exit *exec.ExitError
		if _, why, ok := strings.Cut(err.Error(), ": "); ok && errors.As(err, &exit) { // the command says why, its number says nothing
			err = errors.New(cell.Clean(why))
		}
		return nil, err
	}
	var got struct {
		Mates []model.Crew `json:"mates"`
	}
	if json.Unmarshal(b, &got) != nil || got.Mates == nil {
		return nil, errors.New("answer is not readable: " + strconv.Quote(string(b[:min(len(b), 60)])))
	}
	for i := range got.Mates {
		m := &got.Mates[i]
		m.Name = cell.Clean(m.Name)
		for k := range m.Tasks {
			crewTask(&m.Tasks[k])
		}
		m.Tasks = slices.DeleteFunc(m.Tasks, func(t model.CrewTask) bool { return t.ID == "" })
	}
	return slices.DeleteFunc(got.Mates, func(m model.Crew) bool { return m.Name == "" }), nil
}

// crewTask makes one answer fit to be shown. A state this version does not
// know waits, and only a task that is done can be cleared.
func crewTask(t *model.CrewTask) {
	for _, s := range []*string{&t.Title, &t.Waits, &t.Note, &t.Why} {
		*s = cell.Clean(*s)
	}
	if t.Title == "" {
		t.Title = cell.Clean(t.ID)
	}
	switch t.State {
	case model.CrewDoing, model.CrewDone, model.CrewClearing:
	default:
		t.State = model.CrewWaiting
	}
	t.Clear = t.Clear && t.State == model.CrewDone
	links := t.Links[:0]
	for _, l := range t.Links {
		if safe, ok := words.SafeLink(l.URL); ok {
			if name := cell.Clean(l.Label); name != "" {
				safe.Label = name
			}
			links = append(links, safe)
		}
	}
	t.Links = links
}
