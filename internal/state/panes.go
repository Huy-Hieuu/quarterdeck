package state

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Panes says how the person arranged the live view.
type Panes struct {
	Column int `json:"column,omitempty"` // cells of the decision, 0 is the usual width
}

const panes = "panes.json"

// Panes returns what was arranged last time. What cannot be is the usual place.
func (f File) Panes() (p Panes) {
	if f.Dir == "" || f.check() != nil {
		return p
	}
	b, err := os.ReadFile(filepath.Join(f.Dir, panes))
	if err != nil || len(b) > 1<<10 || json.Unmarshal(b, &p) != nil || p.Column < 0 || p.Column > 1000 {
		return Panes{}
	}
	return p
}

// SavePanes keeps it for the next start. The demo keeps nothing.
func (f File) SavePanes(p Panes) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return f.write(panes, append(b, '\n'))
}
