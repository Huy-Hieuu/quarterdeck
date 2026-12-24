package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	load := func(text string) (*Config, error) {
		p := filepath.Join(t.TempDir(), "c.json")
		os.WriteFile(p, []byte(text), 0o644)
		return Load(p)
	}
	c, err := load(`{"lang":"vi","firstmate_homes":[{"path":"~/fleet"}],"ask":{"command":["model","-p"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(c.Homes[0].Path) || c.Homes[0].Name == "" || !c.Ask.On() || c.Ask.Timeout == 0 || c.Rewrite.On() || c.Deliver.On() {
		t.Errorf("%+v", c)
	}
	for text, want := range map[string]string{
		`{"lang":"fr"}`:                             "lang",
		`{"ask":{"command":"model -p"}}`:            "command",
		`{"firstmate_homes":[{"path":"fleet"}]}`:    "absolute",
		`{"hours":99}`:                              "hours",
		`{"projects":["a"]}`:                        "projects",
		`{"new_one":1,"port":"80"}`:                 "port",
		`{"trusted_link_hosts":["https://x.com/"]}`: "trusted_link_hosts",
		`{"repeats":[{"name":"x","state":"half"}]}`: "state",
	} {
		if _, err := load(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", text, err)
		}
	}
	for text, odd := range map[string]string{
		`{"lang":"vi","langg":"en"}`:                "langg",
		`{"lang":"vi","new_one":{"a":[1]}}`:         "new_one",
		`{"lang":"vi","ask":{"command":[],"xx":1}}`: "xx",
		`{"lang":"vi"}`:                             "",
	} {
		if c, err := load(text); err != nil || c.Lang != "vi" || c.Odd != odd {
			t.Errorf("%s: %+v %v", text, c, err)
		}
	}
	if _, err := Load(filepath.Join(t.TempDir(), "none.json")); err == nil {
		t.Error("a named file that is missing must be an error")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	if _, err := Load(""); err != nil {
		t.Errorf("no file at all is fine: %v", err)
	}
}
