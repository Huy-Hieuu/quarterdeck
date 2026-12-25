package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Huy-Hieuu/quarterdeck/internal/cell"
	"github.com/Huy-Hieuu/quarterdeck/internal/model"
)

// Presets asks omp for its named sets of models, in the order of its config.
func Presets(ctx context.Context, timeout time.Duration) ([]model.Preset, error) {
	b, err := Run(ctx, []string{"omp", "config", "get", "modelPresets", "--json"}, "", timeout, 0)
	if err != nil {
		return nil, err
	}
	return parsePresets(b)
}

func parsePresets(b []byte) ([]model.Preset, error) {
	var v struct{ Value json.RawMessage }
	bad := errors.New("the presets of omp are not readable")
	if json.Unmarshal(b, &v) != nil {
		return nil, bad
	}
	d := json.NewDecoder(bytes.NewReader(v.Value)) // a map would lose the order
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil, bad
	}
	var out []model.Preset
	for d.More() {
		name, err := d.Token()
		var p struct {
			ModelRoles           map[string]*string
			DefaultThinkingLevel string
		}
		if err != nil || d.Decode(&p) != nil {
			return nil, bad
		}
		x := model.Preset{Name: name.(string), Level: p.DefaultThinkingLevel}
		if m := p.ModelRoles["default"]; m != nil {
			s, level, _ := strings.Cut(*m, ":")
			if x.Model = shortModel(s); level != "" && level != "inherit" {
				x.Level = level
			}
		}
		if x.Name != "" && cell.Clean(x.Name) == x.Name && !strings.ContainsAny(x.Name, " \t") { // it is typed as one word
			out = append(out, x)
		}
	}
	return out, nil
}

// shortModel is a model without its provider.
func shortModel(s string) string {
	if _, m, ok := strings.Cut(s, "/"); ok {
		s = m
	}
	return strings.TrimPrefix(s, "claude-")
}

// SetPreset is what the command gets that puts one session on a preset.
type SetPreset struct {
	Preset  string `json:"preset"`
	Session string `json:"session"` // the id omp gave it
	File    string `json:"file"`
	PID     int    `json:"pid"`
	Folder  string `json:"folder"`
	Mate    string `json:"mate,omitempty"`
	Task    string `json:"task,omitempty"`
}

// Tell runs that command.
func (s SetPreset) Tell(ctx context.Context, argv []string, timeout time.Duration) error {
	in, err := json.Marshal(s)
	if err == nil {
		_, err = Run(ctx, argv, string(in), timeout, 0)
	}
	return err
}
