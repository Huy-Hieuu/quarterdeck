package card

import (
	"encoding/json"
	"errors"
	"fmt"
)

// A flow says in two to five short steps how something works. A card has one
// for each choice, and may have one for today, so that the choices can be
// compared step by step.

// End is what comes of a choice.
type End struct {
	Text string `json:"text"`
	Tone string `json:"tone,omitempty"` // good, warn, bad, or "" for neither
}

const (
	leastSteps = 2
	mostSteps  = 5
)

// parseSteps reads one flow. what names it in the error.
func parseSteps(b json.RawMessage, what string, least int) ([]string, error) {
	if len(b) == 0 || string(b) == "null" {
		return nil, nil
	}
	var in []string
	if json.Unmarshal(b, &in) != nil {
		return nil, fmt.Errorf("%s must be a list of short texts", what)
	}
	if len(in) < least || len(in) > mostSteps {
		return nil, fmt.Errorf("%s has %d steps, %d to %d are possible", what, len(in), least, mostSteps)
	}
	out := make([]string, len(in))
	for i, s := range in {
		if out[i] = word(s); out[i] == "" {
			return nil, fmt.Errorf("step %d of %s is empty", i+1, what)
		}
	}
	return out, nil
}

func parseEnd(b json.RawMessage, what string) (*End, error) {
	if len(b) == 0 || string(b) == "null" {
		return nil, nil
	}
	var e End
	if json.Unmarshal(b, &e) != nil {
		return nil, fmt.Errorf(`%s must be {"text": "...", "tone": "good"}`, what)
	}
	if e.Text = word(e.Text); e.Text == "" {
		return nil, fmt.Errorf("%s has no text", what)
	}
	switch e.Tone {
	case "", "good", "warn", "bad":
		return &e, nil
	}
	return nil, fmt.Errorf("the tone of %s is not good, warn or bad", what)
}

// flows puts the flows on a card. One that is not sound takes the others with
// it: half a comparison would mislead.
func (c *Card) flows(now json.RawMessage, steps, ends []json.RawMessage) error {
	n, err := parseSteps(now, "now", 1)
	errs := []error{err}
	any := false
	for i := range c.Options {
		o := &c.Options[i]
		o.Flow, err = parseSteps(steps[i], fmt.Sprintf("flow of option %d", i+1), leastSteps)
		errs = append(errs, err)
		o.End, err = parseEnd(ends[i], fmt.Sprintf("end of option %d", i+1))
		errs = append(errs, err)
		any = any || o.Flow != nil
	}
	if !any && n != nil {
		errs = append(errs, errors.New("now is only drawn beside the flow of an option"))
	}
	for i := range c.Options {
		if o := &c.Options[i]; any && o.Flow == nil {
			errs = append(errs, fmt.Errorf("option %d has no flow, the others do", i+1))
		} else if o.End != nil && o.Flow == nil {
			errs = append(errs, fmt.Errorf("end of option %d needs a flow", i+1))
		}
	}
	for _, err := range errs {
		if err != nil {
			for i := range c.Options {
				c.Options[i].Flow, c.Options[i].End = nil, nil
			}
			return fmt.Errorf("flow: %w", err)
		}
	}
	c.Now = n
	return nil
}
