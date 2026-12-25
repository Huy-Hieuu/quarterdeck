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
	switch name {
	case "move":
		if at.name == u.hover {
			return false
		}
		u.hover = at.name
	case "press":
		u.pressed, u.dragY, u.dragged = at.name, y, false
		u.grip, u.sizing = "", "" // a release that never came must not leave an edge in the hand
		if name, ok := strings.CutPrefix(at.name, "grip:"); ok && !u.narrow {
			u.grip = name
			return true
		}
		return false
	case "drag":
		if u.grip != "" {
			return u.dragTo(x)
		}
		if y == u.dragY || !u.narrow {
			return false
		}
		u.dragged = true
		u.wheel(u.dragY - y)
		u.dragY = y
	case "release":
		if name := u.grip; name != "" { // a press without a move folds the side, or brings it back
			u.grip, u.pressed = "", ""
			u.hover = at.name // the hand may have left the edge it took
			if !u.dragged {
				u.foldPart(name)
			} else {
				u.opt.File.SavePanes(u.panes)
			}
			return true
		}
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
	case u.wipe != nil: // the names of what is cleared
		u.down = max(0, u.down+by)
	case u.view == "work" || u.view == "read" || u.view == "tasks" || u.view == "notes" || u.view == "closely" || u.view == "fleet" && u.withCrew():
		u.sel, u.down = -1, max(u.down+by, 0)
	case u.view == "quota" && u.withSessions():
		switch {
		case u.going != nil && u.going.sure: // the names of what moves
			u.down = max(0, u.down+by)
		case by > 0:
			u.accountsKey("down")
		default:
			u.accountsKey("up")
		}
	case u.view == "dates" || u.view == "quota" || u.view == "back" || u.view == "find":
		u.step(sign(by))
	case u.view == "matter":
		u.down, u.stay = max(u.down+by, 0), true
	case u.view == "":
		u.scroll, u.stay = max(u.scroll+by, 0), true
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
