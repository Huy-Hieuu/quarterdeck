package watch

import (
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
)

// zone is a part of the screen that can be pressed. The table is filled while
// the screen is drawn, so what is drawn and what is pressed cannot differ.
type zone struct {
	name string
	do   func()
}

// zone notes a part and returns its number for the cells that belong to it.
func (u *ui) zone(name string, do func()) paint.Zone {
	u.zones = append(u.zones, zone{name, do})
	return paint.Zone(len(u.zones))
}

// hot reports whether the pointer is over a zone. A finger does not hover.
func (u *ui) hot(z paint.Zone) bool {
	return z > 0 && u.hover != "" && u.zones[z-1].name == u.hover
}

func (u *ui) hit(x, y int) (zone, bool) {
	if u.shown == nil {
		return zone{}, false
	}
	_, z := u.shown.At(x, y)
	if z < 1 || int(z) > len(u.zones) {
		return zone{}, false
	}
	return u.zones[z-1], true
}

// pointer handles what the mouse or a finger does. It reports whether the
// screen may look different now.
func (u *ui) pointer(name string, x, y int) bool {
	if u.shown != nil && u.ringEvent(name, x, y) {
		return true
	}
	at, _ := u.hit(x, y)
	if u.grab.edge != "" {
		switch name {
		case "drag":
			return u.pull(x, y)
		case "release":
			if u.pull(x, y); u.dropEdge() {
				u.pressed, u.hover = "", ""
				return true
			}
		case "move", "press": // it was let go outside of the window
			if u.dropEdge() {
				u.pressed = ""
			}
		}
	}
	switch name {
	case "move":
		if at.name == u.hover {
			return false
		}
		u.hover = at.name
	case "press":
		u.pressed, u.dragY, u.dragged = at.name, y, false
		u.takeEdge(at, x, y)
		return false
	case "drag":
		if y == u.dragY || !u.narrow {
			return false
		}
		u.dragged = true
		u.wheel(u.dragY - y)
		u.dragY = y
	case "release":
		if u.pressed == "" || at.name != u.pressed || u.dragged {
			u.pressed = ""
			return false
		}
		u.pressed = ""
		if at.do != nil {
			at.do()
		}
		if u.narrow {
			u.hover = "" // a finger is gone after the tap
		}
	case "wheel-up":
		u.wheel(-2)
	case "wheel-down":
		u.wheel(2)
	}
	return true
}

func (u *ui) wheel(by int) {
	switch {
	case u.view == "work" || u.view == "read" || u.view == "tasks" || u.view == "notes" || u.view == "closely" || u.view == "quota":
		u.sel, u.down = -1, max(u.down+by, 0)
	case u.view == "dates":
		u.step(sign(by))
	case u.view == "" && u.narrow:
		u.scroll = max(u.scroll+by, 0)
	case u.view == "":
		u.talkUp = max(u.talkUp-by, 0)
	}
}

func sign(n int) int {
	if n < 0 {
		return -1
	}
	return 1
}

// over returns the number in the name of the zone under the pointer: opt:2.
func (u *ui) over(kind string) int {
	rest, ok := strings.CutPrefix(u.hover, kind+":")
	if !ok || len(rest) != 1 {
		return -1
	}
	return int(rest[0] - '0')
}
