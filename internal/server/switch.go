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
	if err := f.Switch(h.ctx, s); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(map[string]string{"err": err.Error()})
		return
	}
	f.ReadSessions(h.ctx)
	h.Publish()
	w.WriteHeader(http.StatusNoContent)
}
