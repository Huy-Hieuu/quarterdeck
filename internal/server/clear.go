package server

import (
	"context"
	"net/http"
	"slices"

	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// Clearer is a feed that can ask the mates to clear tasks that are done.
type Clearer interface {
	CanClear() bool
	Clear(ctx context.Context, tasks []string) error
}

// clearTasks asks for tasks to be cleared. It takes only those the screen
// shows as safe to clear.
func (h *Hub) clearTasks(w http.ResponseWriter, tasks []string) {
	f, ok := h.feed.(Clearer)
	h.mu.Lock()
	snap := h.snap
	h.mu.Unlock()
	ok = ok && f.CanClear() && snap != nil && len(tasks) > 0
	for _, id := range tasks {
		ok = ok && slices.ContainsFunc(snap.Team, func(m model.Crew) bool {
			return slices.ContainsFunc(m.Tasks, func(t model.CrewTask) bool { return t.ID == id && t.Clear })
		})
	}
	if !ok {
		http.Error(w, "not possible now", http.StatusConflict)
		return
	}
	if err := f.Clear(h.ctx, tasks); err != nil {
		h.refuse(w, err)
		return
	}
	h.Publish()
	w.WriteHeader(http.StatusNoContent)
}
