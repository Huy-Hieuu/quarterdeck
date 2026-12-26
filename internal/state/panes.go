package state

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Panes says how the person arranged the live view. The middle takes what the
// two sides leave.
type Panes struct {
	Column int  `json:"column,omitempty"`  // from older versions, not used
	List   int  `json:"list,omitempty"`    // cells of the list on the left, 0 is the usual width
	Side   int  `json:"side,omitempty"`    // cells of the side on the right
	NoList bool `json:"no_list,omitempty"` // the list is folded away
	NoSide bool `json:"no_side,omitempty"`

	WithSide bool `json:"with_side,omitempty"` // the person asked for the side beside matters, where it is folded at first
}

const panes = "panes.json"

// Panes returns what was arranged last time. What cannot be is the usual place.
func (f File) Panes() (p Panes) {
	if f.Dir == "" || f.check() != nil {
		return p
	}
	b, err := os.ReadFile(filepath.Join(f.Dir, panes))
	if err != nil || len(b) > 1<<10 || json.Unmarshal(b, &p) != nil || min(p.Column, p.List, p.Side) < 0 || max(p.Column, p.List, p.Side) > 1000 {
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
