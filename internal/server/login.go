package server

import (
	"context"
	"net/http"
	"slices"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// Signer is a feed that can log in to an account again. Login only starts it:
// how it goes stands in the snapshot. StopLogin returns when nothing of it
// runs any more.
type Signer interface {
	CanLogin() bool
	Login(ctx context.Context, id string) error
	StopLogin()
}

// signIn starts the login of an account that is on the screen, or stops the
// one that waits.
func (h *Hub) signIn(w http.ResponseWriter, event, id string) {
	f, ok := h.feed.(Signer)
	h.mu.Lock()
	snap := h.snap
	h.mu.Unlock()
	ok = ok && f.CanLogin() && snap != nil
	if ok && event == "cancel" {
		f.StopLogin()
	} else if ok = ok && slices.ContainsFunc(snap.Accounts, func(a model.Account) bool { return a.ID == id && a.Sign != nil }); ok {
		if err := f.Login(h.ctx, id); err != nil {
			h.refuse(w, err)
			return
		}
	}
	if !ok {
		http.Error(w, "not possible now", http.StatusConflict)
		return
	}
	h.Publish()
	w.WriteHeader(http.StatusNoContent)
}
