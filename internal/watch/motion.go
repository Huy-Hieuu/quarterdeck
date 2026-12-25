package watch

import (
	"math"
	"time"
)

// A motion says that something changed. It runs once and ends; nothing here
// asks for a frame when nothing moves.
type motion struct {
	at    time.Time
	long  time.Duration
	fps   int
	about string // the decision, date or account it is for
}

// The motions, by name.
const (
	leaving   = "leaving"   // an answer closes its card and the next one opens
	turning   = "turning"   // another card, by hand
	rising    = "rising"    // a card comes into an empty screen
	arriving  = "arriving"  // a row is new
	revealing = "revealing" // an answer to a question came
	thinking  = "thinking"  // it is on its way
	picturing = "picturing" // the picture shows another choice
	refilling = "refilling" // a quota is full again
	undoing   = "undoing"   // the time to take an answer back runs down
	asking    = "asking"    // the agent works on a question
	marking   = "marking"   // a row the agent changed
	arming    = "arming"    // a yes or a no that may still be the start of a word
	reading   = "reading"   // a matter is open: after this time the person has seen it
)

const forever = 24 * time.Hour

var motions = map[string]motion{
	leaving:   {long: 320 * time.Millisecond, fps: 25},
	turning:   {long: 160 * time.Millisecond, fps: 25},
	rising:    {long: 240 * time.Millisecond, fps: 13},
	arriving:  {long: 240 * time.Millisecond, fps: 25},
	revealing: {long: 280 * time.Millisecond, fps: 25},
	thinking:  {long: forever, fps: 3},
	picturing: {long: 640 * time.Millisecond, fps: 25},
	refilling: {long: 700 * time.Millisecond, fps: 30},
	undoing:   {long: undoFor, fps: 4},
	asking:    {long: forever, fps: 3},
	marking:   {long: 2600 * time.Millisecond, fps: 12},
	arming:    {long: armFor, fps: 1},
	reading:   {long: lookFor, fps: 1},
}

const (
	undoFor   = 8 * time.Second
	noteFor   = 1800 * time.Millisecond // a word at the foot that needs no answer
	breathFps = 4
)

// play starts a motion. With less motion only the ones that carry a time run.
func (u *ui) play(name, about string) {
	m := motions[name]
	switch {
	case !u.less:
	case name == undoing || name == thinking || name == asking || name == marking || name == arming || name == reading:
		m.fps = 1
	default:
		return
	}
	m.at, m.about = u.now(), about
	u.moves[name] = m
}

func (u *ui) stop(name string) { delete(u.moves, name) }

// part is how far a motion is, 1 when it does not run.
func (u *ui) part(name string) float64 {
	m, ok := u.moves[name]
	if !ok {
		return 1
	}
	return min(max(float64(u.now().Sub(m.at))/float64(m.long), 0), 1)
}

// on reports a running motion for this decision, date or account.
func (u *ui) on(name, about string) bool {
	m, ok := u.moves[name]
	return ok && m.about == about
}

// settle ends what is over.
func (u *ui) settle() {
	for name, m := range u.moves {
		if u.now().Sub(m.at) >= m.long {
			delete(u.moves, name)
			switch name {
			case arming:
				u.fire()
			case reading:
				u.looked(m.about)
			}
		}
	}
}

// nextFrame is the time of the next picture that differs, or a later time.
func (u *ui) nextFrame(before time.Time) time.Time {
	next := before
	frame := func(at time.Time, fps int) {
		step := time.Second / time.Duration(fps)
		t := at.Add((u.now().Sub(at)/step + 1) * step)
		if t.Before(next) {
			next = t
		}
	}
	for _, m := range u.moves {
		if m.fps > 1 || m.long > 2*time.Second {
			frame(m.at, m.fps)
		}
		if end := m.at.Add(m.long); end.Before(next) {
			next = end
		}
	}
	if u.breathing && !u.less && !u.blurred {
		frame(u.born, breathFps)
	}
	return next
}

func ease(p float64) float64 { return 1 - math.Pow(1-p, 3) }

// breath is the strength of the mark of a working agent, 0 to 1, in ten steps
// that take two and a half seconds.
func (u *ui) breath() float64 {
	if u.less || u.blurred {
		return 1
	}
	k := int(u.now().Sub(u.born)*breathFps/time.Second) % 10
	return .8 + .2*math.Cos(2*math.Pi*float64(k)/10) // at its faintest the sign is still 3 to 1 on its ground
}
