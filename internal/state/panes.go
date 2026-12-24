package state

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Panes says where the borders of the live view stand, as a share of the
// screen, so that it holds for a window of any size. 0 is the usual place.
type Panes struct {
	Decision float64 `json:"decision,omitempty"` // of the width; 1: nothing stands beside it
	Team     float64 `json:"team,omitempty"`     // where Team ends, of the height
	Quota    float64 `json:"quota,omitempty"`    // where Quota ends, of the height
	Queue    float64 `json:"queue,omitempty"`    // the height of "Up next"
}

const panes = "panes.json"

// Panes returns the borders of last time. What cannot be is the usual place.
func (f File) Panes() (p Panes) {
	if f.Dir == "" || f.check() != nil {
		return p
	}
	b, err := os.ReadFile(filepath.Join(f.Dir, panes))
	if err != nil || len(b) > 1<<10 || json.Unmarshal(b, &p) != nil {
		return Panes{}
	}
	for _, v := range []*float64{&p.Decision, &p.Team, &p.Quota, &p.Queue} {
		if !(*v >= 0 && *v <= 1) {
			*v = 0
		}
	}
	return p
}

// SavePanes keeps the borders for the next start. The demo keeps nothing.
func (f File) SavePanes(p Panes) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return f.write(panes, append(b, '\n'))
}
