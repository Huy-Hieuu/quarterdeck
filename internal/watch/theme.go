package watch

import (
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strings"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
	"github.com/Huy-Hieuu/quarterdeck/internal/paint"
	"github.com/Huy-Hieuu/quarterdeck/internal/tty"
	"github.com/Huy-Hieuu/quarterdeck/internal/words"
)

// pickTheme finds the colours to start with: the flag, then what was chosen
// last, then what fits the terminal. auto is true when it may still change.
func pickTheme(o Options) (t *paint.Theme, auto bool) {
	if !o.Colour {
		return paint.Mono, false
	}
	if t = paint.Named(o.Theme); t != nil {
		return t, false
	}
	if o.Theme == "" {
		if t = paint.Named(o.File.Look()); t != nil {
			return t, false
		}
	}
	if c := os.Getenv("COLORTERM"); c != "truecolor" && c != "24bit" {
		return paint.Named("ansi"), false
	}
	return paint.Themes[0], true
}

// follow answers a terminal that says it is light or dark.
func (u *ui) follow(light bool) bool {
	if !u.auto {
		return false
	}
	u.p = paint.Themes[0]
	if light {
		u.p = paint.Named("giay")
	}
	return true
}

func (u *ui) nextTheme() {
	if u.p == paint.Mono {
		return // NO_COLOR
	}
	i := 0
	for j, t := range paint.Themes {
		if t == u.p {
			i = (j + 1) % len(paint.Themes)
		}
	}
	u.p, u.auto = paint.Themes[i], false
	u.opt.File.SaveLook(u.p.ID) // only a taste: without it the next start looks as before
	u.say(u.words.T("colours")+": "+u.words.T("theme-"+u.p.ID), noteFor)
}

// probe asks the terminal how wide it draws the signs. The answers come like
// keys; nothing waits for them.
func (u *ui) probe() {
	var b strings.Builder
	for _, s := range u.sign.each() {
		b.WriteString("\x1b[H" + *s + "\x1b[6n")
	}
	os.Stdout.WriteString(b.String())
	c := os.Getenv("COLORTERM")
	u.rich = u.opt.Colour && (c == "truecolor" || c == "24bit")
	u.askColours()
}

// askColours asks what the terminal's own colours are, for the theme that uses
// them.
func (u *ui) askColours() {
	if u.rich {
		os.Stdout.WriteString(tty.AskColours())
	}
}

// learn takes one answer.
func (u *ui) learn(i int, rgb uint32) bool {
	if was, ok := u.own[i]; ok && was == rgb {
		return false
	}
	if u.own == nil {
		u.own = map[int]uint32{}
	}
	u.own[i], u.chatOf = rgb, nil
	return u.p.Flat
}

// chatTheme is the theme of the place where one talks.
func (u *ui) chatTheme() *paint.Theme {
	if was := u.p; u.chatOf != was {
		base := was
		bg, knows := u.own[tty.Ground]
		ink, both := u.own[tty.Ink]
		if was.ID == "ansi" && knows && both {
			sixteen := map[int]paint.Color{}
			for i, c := range u.own {
				sixteen[i] = paint.RGB(c)
			}
			base = paint.Own(paint.RGB(bg), paint.RGB(ink), sixteen)
		}
		u.chat, u.chatOf = base.Chat(), was
	}
	return u.chat
}

// inChat draws with that theme until the function it returns is called. What is
// kept from one picture to the next must be made outside of it.
func (u *ui) inChat() (back func()) {
	was := u.p
	u.p = u.chatTheme()
	return func() { u.p = was }
}

// measure takes one answer: the column after a sign.
func (u *ui) measure(column int) bool {
	list := u.sign.each()
	if u.measured >= len(list) {
		return false
	}
	i := u.measured
	u.measured++
	if column == 1 {
		return false
	}
	*list[i] = plainer[i]
	u.screen.Clear() // the wide one may have moved others
	return true
}

// browse opens a link of the open card in the browser of this machine. Only
// the links that the server found safe come here, and they are looked at again.
func (u *ui) browse(url string) {
	l, ok := words.SafeLink(url)
	if !ok {
		return
	}
	tool := "xdg-open"
	if runtime.GOOS == "darwin" {
		tool = "open"
	}
	remote := os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != ""
	if !remote {
		c := exec.Command(tool, l.URL)
		if c.Start() == nil {
			go c.Wait()
			u.say(u.words.T("opened"), noteFor)
			return
		}
	}
	u.say(l.URL, 5*toastFor)
}

// tidy cleans every text of a snapshot once, so that what draws it can count
// its cells. Ids and replies go back to the server and stay as they are.
func tidy(s *model.Snapshot) { clean(reflect.ValueOf(s).Elem()) }

var kept = map[string]bool{"ID": true, "Rev": true, "Base": true, "Reply": true, "Task": true, "URL": true, "Marks": true, "Path": true, "Pic": true, "Body": true, "Match": true}

func clean(v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		if s := v.String(); s != "" {
			if c := cell.Clean(s); c != s {
				v.SetString(c)
			}
		}
	case reflect.Pointer:
		if !v.IsNil() {
			clean(v.Elem())
		}
	case reflect.Slice:
		if k := v.Type().Elem().Kind(); k != reflect.String && k != reflect.Struct && k != reflect.Pointer {
			return
		}
		for i := range v.Len() {
			clean(v.Index(i))
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if !kept[v.Type().Field(i).Name] {
				clean(v.Field(i))
			}
		}
	}
}
