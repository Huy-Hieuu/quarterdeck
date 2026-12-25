package deck

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
)

// sessions names the open sessions by the work of their folder, and says which
// account the settings ask for.
func (b *builder) sessions() {
	type place struct {
		mate, task, name string
		done             bool
	}
	places := map[string]place{}
	for _, h := range b.Homes {
		if h.Path != "" {
			places[filepath.Clean(h.Path)] = place{mate: h.Name, name: h.Name}
		}
	}
	for _, h := range b.Homes {
		for _, t := range h.Tasks {
			if t.Worktree == "" {
				continue
			}
			dir := filepath.Clean(t.Worktree)
			if was, ok := places[dir]; !ok || was.done { // a folder is used again: the work that is open has it
				places[dir] = place{h.Name, h.Name + "/" + t.ID, b.name(t.ID, t.Title), t.Section == "done"}
			}
		}
	}
	of := map[string]string{} // the provider of an account
	for i := range b.snap.Accounts {
		a := &b.snap.Accounts[i]
		if a.ID != "" {
			of[a.ID] = a.Provider
			a.Default = slices.Contains(b.Choices.Default, a.ID)
		}
	}
	want := func(x *model.Session) {
		pick := func(ids []string) string {
			for _, id := range ids {
				if of[id] == x.Provider {
					return id
				}
			}
			return ""
		}
		x.Want = pick(b.Choices.Folders[x.Folder])
		if x.Own = x.Want != ""; !x.Own {
			x.Want = pick(b.Choices.Default)
		}
	}
	if b.Input.Sessions == nil {
		return
	}
	out, count := slices.Clone(b.Input.Sessions), map[string]int{}
	for i := range out {
		x := &out[i]
		x.Name = source.PlainTitle(x.Name)
		title := x.Name
		for dir := x.Folder; ; dir = filepath.Dir(dir) {
			if p, ok := places[dir]; ok {
				x.Name, x.Mate, x.Task = p.name, p.mate, p.task
				break
			}
			if dir == filepath.Dir(dir) {
				break
			}
		}
		if x.Name == "" {
			x.Name = filepath.Base(x.Folder)
		}
		if count[x.Name]++; count[x.Name] > 1 && title != "" && title != x.Name { // two talks about one piece of work
			x.Name += " · " + title
		}
		x.Name = strings.TrimSpace(x.Name)
		want(x)
		x.Subs = slices.Clone(x.Subs)
		for j := range x.Subs {
			want(&x.Subs[j])
		}
	}
	// A mate stands before its work. The order never follows the clock, so no row
	// moves away under the person when another one works.
	slices.SortStableFunc(out, func(a, b model.Session) int {
		return cmp.Or(cmp.Compare(a.Mate, b.Mate), cmp.Compare(a.Task, b.Task), cmp.Compare(a.Name, b.Name))
	})
	b.snap.Sessions, b.snap.Presets = out, b.Input.Presets
}
