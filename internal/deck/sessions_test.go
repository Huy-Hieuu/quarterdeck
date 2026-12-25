package deck

import (
	"testing"

	"github.com/Huy-Hieuu/quarterdeck/internal/config"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
)

func TestSessionsAreNamedByTheirWork(t *testing.T) {
	in := Input{Now: now, Config: config.Default(), Homes: []*source.Home{{Name: "shop", Path: "/s", Tasks: []*source.Task{
		{ID: "old", Title: "Old work", Section: "done", Worktree: "/w/1"},
		{ID: "cart", Title: "Cart page", Section: "in flight", Worktree: "/w/1"}}}},
		Accounts: []model.Account{{ID: "one", Provider: "claude"}, {ID: "two", Provider: "claude"}, {ID: "g", Provider: "grok"}},
		Choices:  source.Choices{Default: []string{"g", "one"}, Folders: map[string][]string{"/w/1": {"two"}}},
		Sessions: []model.Session{
			{ID: "1", Folder: "/w/1", Name: "✳ Talk", Provider: "claude", Account: "one"},
			{ID: "2", Folder: "/s", Name: "Lead", Provider: "claude", Account: "one"},
			{ID: "3", Folder: "/s/deep", Name: "Second talk", Provider: "claude", Account: "one"},
			{ID: "4", Folder: "/else/lab", Provider: "claude"},
		}}
	got := map[string]model.Session{}
	s := Build(in)
	for _, x := range s.Sessions {
		got[x.ID] = x
	}
	if x := got["1"]; x.Name != "Cart page" || x.Mate != "shop" || x.Task != "shop/cart" || x.Want != "two" || !x.Own {
		t.Errorf("the work of a folder: %+v", x)
	}
	if x := got["2"]; x.Name != "shop" || x.Task != "" || x.Want != "one" || x.Own {
		t.Errorf("the mate itself: %+v", x)
	}
	if x := got["3"]; x.Name != "shop · Second talk" || x.Mate != "shop" {
		t.Errorf("a second talk: %+v", x)
	}
	if x := got["4"]; x.Name != "lab" || x.Mate != "" {
		t.Errorf("a folder of nobody: %+v", x)
	}
	if !s.Accounts[0].Default || s.Accounts[1].Default {
		t.Errorf("%+v", s.Accounts)
	}
	if in.Sessions = nil; Build(in).Sessions != nil {
		t.Error("not read is not the same as none open")
	}
}
