package server

import (
	"encoding/json"
	"net/http"
	"slices"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/source"
)

// move changes the account of folders, of the default when there is none, or
// takes the last change back. It takes only folders and accounts that are on
// the screen.
func (h *Hub) move(w http.ResponseWriter, event string, folders []string, account, by string) {
	f, ok := h.feed.(Switcher)
	h.mu.Lock()
	snap := h.snap
	h.mu.Unlock()
	ok = ok && snap != nil && f.CanSwitch()
	if by != "chat" {
		by = "key"
	}
	s := source.Switch{Do: "undo", By: by}
	if ok && event != "undo" {
		s = source.Switch{Do: "set", Folders: folders, Account: account, By: by}
		ok = slices.ContainsFunc(snap.Accounts, func(a model.Account) bool { return a.ID == account && a.Usable() }) || account == "" && len(folders) > 0
		for _, p := range folders {
			ok = ok && slices.ContainsFunc(snap.Sessions, func(x model.Session) bool { return x.Folder == p })
		}
	}
	if !ok {
		http.Error(w, "not possible now", http.StatusConflict)
		return
	}
	h.switched(w, f, f.Switch(h.ctx, s))
}

// preset puts one session on a preset, both as they are on the screen.
func (h *Hub) preset(w http.ResponseWriter, id, name string) {
	f, ok := h.feed.(Switcher)
	h.mu.Lock()
	snap := h.snap
	h.mu.Unlock()
	i := -1
	if ok && snap != nil && f.CanPreset() && slices.ContainsFunc(snap.Presets, func(p model.Preset) bool { return p.Name == name }) {
		i = slices.IndexFunc(snap.Sessions, func(x model.Session) bool { return x.ID == id })
	}
	if i < 0 {
		http.Error(w, "not possible now", http.StatusConflict)
		return
	}
	h.switched(w, f, f.SetPreset(h.ctx, snap.Sessions[i], name))
}

// refuse says why a command did not do it.
func (h *Hub) refuse(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusConflict)
	json.NewEncoder(w).Encode(map[string]string{"err": err.Error()})
}

// switched answers how it went, and looks at the sessions again.
func (h *Hub) switched(w http.ResponseWriter, f Switcher, err error) {
	if err != nil {
		h.refuse(w, err)
		return
	}
	f.ReadSessions(h.ctx)
	h.Publish()
	w.WriteHeader(http.StatusNoContent)
}
