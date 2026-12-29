// Package config reads the one JSON file a user may write.
package config

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Command is an optional program: an argument list, never a shell string.
type Command struct {
	Command []string `json:"command"`
	Timeout int      `json:"timeout_seconds"`
}

// On reports whether the command is configured.
func (c Command) On() bool { return len(c.Command) > 0 }

// Home is one firstmate home folder.
type Home struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// Repeat is a word group that counts one kind of error.
type Repeat struct {
	Name  string   `json:"name"`
	Words []string `json:"words"`
	Why   string   `json:"why"`
	Fix   string   `json:"fix"`
	State string   `json:"state"`
}

// Config is the whole file.
type Config struct {
	Odd string `json:"-"` // a key of the file that this version does not know

	Lang  string `json:"lang"`
	Port  int    `json:"port"`
	Hours int    `json:"hours"`

	// TrustedLinkHosts are the hosts a short link label may stand for alone.
	TrustedLinkHosts []string `json:"trusted_link_hosts"`

	AwayAfter int               `json:"away_after_minutes"`
	Names     map[string]string `json:"names"`              // task id to a short name
	Projects  map[string]string `json:"projects,omitempty"` // repo, or start of a task id, to the name shown
	Homes     []Home            `json:"firstmate_homes"`

	Rex struct {
		Off     bool `json:"off"`
		Every   int  `json:"every_seconds"`
		Timeout int  `json:"timeout_seconds"`
	} `json:"rex"`

	Quota struct {
		Off      bool              `json:"off"`
		OmpUsage []string          `json:"omp_usage"`
		QuotaAxi []string          `json:"quota_axi"`
		Every    int               `json:"every_seconds"`
		Timeout  int               `json:"timeout_seconds"`
		Names    map[string]string `json:"names"`
		Hide     []string          `json:"hide"`
		OmpLogin []string          `json:"omp_login"` // gets the name of the provider as its last word
		OmpDB    string            `json:"omp_db"`    // where omp keeps the dates of its logins
	} `json:"quota"`

	Accounts struct {
		Sessions string   `json:"sessions,omitempty"` // folder with the session files of omp, "": they are not read
		Command  []string `json:"command,omitempty"`  // reads and changes which account a folder uses
		Presets  []string `json:"presets,omitempty"`  // puts one session on a preset of omp
		Every    int      `json:"every_seconds,omitempty"`
		Timeout  int      `json:"timeout_seconds,omitempty"`
	} `json:"accounts,omitzero"`

	Team struct {
		Command []string `json:"command"` // reads the tasks of every mate, and asks for those that are done to be cleared
		Every   int      `json:"every_seconds,omitempty"`
		Timeout int      `json:"timeout_seconds,omitempty"`
	} `json:"team,omitzero"`

	// The person's own calendar: a command that prints its events, read only.
	Calendar struct {
		Command []string `json:"command"`
		Every   int      `json:"every_seconds,omitempty"`
		Timeout int      `json:"timeout_seconds,omitempty"`
	} `json:"calendar,omitzero"`

	Lavish struct {
		Off     bool     `json:"off"`
		Command []string `json:"command"`
		Every   int      `json:"every_seconds"`
		Timeout int      `json:"timeout_seconds"`
	} `json:"lavish"`

	Ask     Command `json:"ask"`     // answers questions about a decision
	Rewrite Command `json:"rewrite"` // rewrites a status sentence
	Deliver struct {
		Command
		Undo int `json:"undo_seconds"`
	} `json:"deliver"` // sends a chosen reply
	Forward Command `json:"forward"`           // sends a question the record does not answer
	Replies string  `json:"replies,omitempty"` // folder with the answers to those questions
	Agent   Command `json:"agent"`             // answers the person in every section of the terminal view

	Repeats     []Repeat `json:"repeats"`
	FrictionLog string   `json:"friction_log"`
	Daily       string   `json:"measured_daily"`
	Weekly      string   `json:"measured_weekly"`

	// What a first mate writes for the person, see the README.
	Cards    string `json:"cards,omitempty"`    // folder with decision cards
	Work     string `json:"work,omitempty"`     // file with dates and work
	Subjects string `json:"subjects,omitempty"` // log of subjects, one line for each thing said

	// What the person follows over days, written by a program outside
	// quarterdeck: a file, or a command that prints the same.
	Matters struct {
		Off     bool     `json:"off,omitempty"` // no matters, also in the demo
		File    string   `json:"file,omitempty"`
		Command []string `json:"command,omitempty"`
		Every   int      `json:"every_seconds,omitempty"`
		Timeout int      `json:"timeout_seconds,omitempty"`
	} `json:"matters,omitzero"`
}

// DefaultPath is where the file is looked for.
func DefaultPath() string { return filepath.Join(xdg("XDG_CONFIG_HOME", ".config"), "config.json") }

// StateDir is where the snapshot and the answers are kept.
func StateDir() string { return xdg("XDG_STATE_HOME", ".local/state") }

func xdg(env, fallback string) string {
	if d := os.Getenv(env); filepath.IsAbs(d) {
		return filepath.Join(d, "quarterdeck")
	}
	return Expand("~/" + fallback + "/quarterdeck")
}

// Env is the variable that may name the file.
const Env = "QUARTERDECK_CONFIG"

// Path is the file Load reads: path, else the one named by the environment,
// else the default one.
func Path(path string) string {
	if path == "" {
		path = os.Getenv(Env)
	}
	if path == "" {
		return DefaultPath()
	}
	return Expand(path)
}

// Load reads path, else the file named by the environment, else the default
// one. A missing file is fine when it was not asked for by name.
func Load(path string) (*Config, error) {
	c := &Config{}
	named := path != "" || os.Getenv(Env) != ""
	path = Path(path)
	b, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist) && !named:
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(b, c); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		// A key of a newer version must not stop this one. It may be a typo too,
		// so somebody has to say it.
		d := json.NewDecoder(bytes.NewReader(b))
		d.DisallowUnknownFields()
		if err := d.Decode(&Config{}); err != nil {
			c.Odd = strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		}
	}
	c.fill()
	return c, c.Check()
}

// Default is the configuration without a file.
func Default() *Config {
	c := &Config{}
	c.fill()
	return c
}

func (c *Config) fill() {
	if c.Lang == "" {
		c.Lang = "en"
	}
	def(&c.Port, 4180)
	def(&c.Hours, 6)
	def(&c.AwayAfter, 120)
	for i := range c.Homes {
		c.Homes[i].Path = Expand(c.Homes[i].Path)
		if c.Homes[i].Name == "" {
			c.Homes[i].Name = "first mate"
		}
	}
	c.FrictionLog, c.Cards, c.Work, c.Replies = Expand(c.FrictionLog), Expand(c.Cards), Expand(c.Work), Expand(c.Replies)
	c.Subjects, c.Matters.File = Expand(c.Subjects), Expand(c.Matters.File)
	if c.Matters.Off {
		c.Matters.File, c.Matters.Command = "", nil
	}
	if len(c.Matters.Command) > 0 {
		def(&c.Matters.Every, 60)
		def(&c.Matters.Timeout, 30)
	}
	def(&c.Rex.Every, 180)
	def(&c.Rex.Timeout, 20)
	def(&c.Quota.Every, 300)
	def(&c.Quota.Timeout, 30)
	if c.Quota.OmpUsage == nil {
		c.Quota.OmpUsage = []string{"omp", "usage", "--json"}
	}
	if c.Quota.QuotaAxi == nil {
		c.Quota.QuotaAxi = []string{"quota-axi", "--json", "--max-age", "5m"}
	}
	if c.Quota.OmpLogin == nil {
		c.Quota.OmpLogin = []string{"omp", "login"}
	}
	if c.Quota.OmpDB == "" {
		c.Quota.OmpDB = "~/.omp/agent/agent.db"
	}
	c.Quota.OmpDB = Expand(c.Quota.OmpDB)
	if c.Accounts.Sessions != "" {
		c.Accounts.Sessions = filepath.Clean(Expand(c.Accounts.Sessions))
		def(&c.Accounts.Every, 20)
		def(&c.Accounts.Timeout, 20)
	}
	if len(c.Team.Command) > 0 {
		def(&c.Team.Every, 60)
		def(&c.Team.Timeout, 60)
	}
	if len(c.Calendar.Command) > 0 {
		c.Calendar.Command = slices.Clone(c.Calendar.Command)
		c.Calendar.Command[0] = Expand(c.Calendar.Command[0])
		def(&c.Calendar.Every, 300)
		def(&c.Calendar.Timeout, 10)
	}
	def(&c.Lavish.Every, 60)
	def(&c.Lavish.Timeout, 10)
	if c.Lavish.Command == nil {
		c.Lavish.Command = []string{"lavish-axi"}
	}
	def(&c.Ask.Timeout, 90)
	def(&c.Rewrite.Timeout, 30)
	def(&c.Deliver.Timeout, 30)
	def(&c.Forward.Timeout, 30)
	def(&c.Agent.Timeout, 120)
	def(&c.Deliver.Undo, 8)
	if c.Repeats == nil {
		c.Repeats = []Repeat{
			{Name: "Network", Words: []string{"vpn", "dns", "unreachable", "timed out", "no route"}},
			{Name: "Login", Words: []string{"401", "403", "token expired", "permission denied", "not signed in"}},
			{Name: "CI", Words: []string{"ci failed", "ci is red", "pipeline failed"}},
			{Name: "Rate limit", Words: []string{"rate limit", "429", "out of quota"}},
		}
	}
}

// Key tells two configs apart. What only changes how things look is left out:
// a snapshot read with the same key says the same.
func (c *Config) Key() string {
	k := *c
	k.Lang, k.Port, k.Agent = "", 0, Command{} // the agent reads the snapshot, it adds nothing to it
	b, _ := json.Marshal(k)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// Check refuses values the program cannot use.
func (c *Config) Check() error {
	if c.Lang != "en" && c.Lang != "vi" {
		return fmt.Errorf("lang must be en or vi, not %q", c.Lang)
	}
	if c.Port > 65535 {
		return fmt.Errorf("port %d does not exist", c.Port)
	}
	if c.Hours < 2 || c.Hours > 24 {
		return errors.New("hours must be between 2 and 24")
	}
	if c.Matters.File != "" && len(c.Matters.Command) > 0 {
		return errors.New("matters: give a file or a command, not both")
	}
	for _, h := range c.Homes {
		if !filepath.IsAbs(h.Path) {
			return fmt.Errorf("firstmate_homes: %q must be an absolute path or start with ~/", h.Path)
		}
	}
	for _, h := range c.TrustedLinkHosts {
		if h == "" || strings.ContainsAny(h, "/:* ") {
			return fmt.Errorf("trusted_link_hosts: %q must be a plain host name such as git.example.com", h)
		}
	}
	for _, r := range c.Repeats {
		switch r.State {
		case "", "you", "wait", "run", "done":
		default:
			return fmt.Errorf("repeats: state of %q must be you, wait, run or done", r.Name)
		}
	}
	return nil
}

func def(p *int, v int) {
	if *p <= 0 {
		*p = v
	}
}

// Expand turns a leading ~/ into the home folder.
func Expand(p string) string {
	if rest, ok := strings.CutPrefix(p, "~/"); ok {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, rest)
		}
	}
	return p
}
