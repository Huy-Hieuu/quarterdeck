package watch

import (
	"context"
	"encoding/base64"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// copied says what happened to a text.
type copied int

const (
	copyFailed copied = iota
	copyDone
	copyAsked // the terminal was asked to do it, it does not say whether it did
)

// clipboard copies text with the program of this system. Over ssh that would
// be the wrong machine, so there the terminal is asked.
func clipboard(ctx context.Context, term io.Writer, text string) copied {
	var tools [][]string
	remote := os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != ""
	switch {
	case remote:
	case runtime.GOOS == "darwin":
		tools = [][]string{{"pbcopy"}}
	default:
		if os.Getenv("WAYLAND_DISPLAY") != "" {
			tools = append(tools, []string{"wl-copy"})
		}
		if os.Getenv("DISPLAY") != "" {
			tools = append(tools, []string{"xclip", "-selection", "clipboard"}, []string{"xsel", "-ib"})
		}
	}
	for _, t := range tools {
		if copyWith(ctx, t, text) {
			return copyDone
		}
	}
	if runtime.GOOS == "darwin" && !remote {
		return copyFailed
	}
	if _, err := io.WriteString(term, "\x1b]52;c;"+base64.StdEncoding.EncodeToString([]byte(text))+"\x07"); err != nil {
		return copyFailed
	}
	return copyAsked
}

func copyWith(ctx context.Context, tool []string, text string) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second) // long, for a machine under load
	defer cancel()
	c := exec.CommandContext(ctx, tool[0], tool[1:]...)
	c.Stdin = strings.NewReader(text)
	c.Env = append(os.Environ(), "LC_CTYPE=UTF-8") // without it pbcopy breaks accents
	return c.Run() == nil
}
