package registre

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"
)

// A probe sees that a site fell, never why. The why is written afterwards,
// by us, in causes.json: an explanation, not a measurement. It sits outside
// the chained journal on purpose, so a cause can be corrected as we learn
// more without touching a single measure; git keeps every version of it.
type Cause struct {
	Target  string    `json:"target"`  // a site of the incident
	Start   time.Time `json:"start"`   // the first failed measure, as in the journal
	Text    string    `json:"cause"`   // in plain French, for anyone
	Fix     string    `json:"fix"`     // what was done, if anything
	Written string    `json:"written"` // YYYY-MM-DD, when we wrote it
}

// LoadCauses reads causes.json; no file means no cause written yet.
func LoadCauses(path string) ([]Cause, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cs []Cause
	if err := json.Unmarshal(b, &cs); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for i, c := range cs {
		if c.Target == "" || c.Start.IsZero() || c.Text == "" {
			return nil, fmt.Errorf("%s: entry %d needs target, start and cause", path, i+1)
		}
		if _, err := time.Parse("2006-01-02", c.Written); err != nil {
			return nil, fmt.Errorf("%s: entry %d: written must be YYYY-MM-DD", path, i+1)
		}
	}
	return cs, nil
}

// Explain gives each incident the cause written for it: same site, and a
// start within a minute of the first failed measure.
func Explain(incidents []Incident, causes []Cause) {
	for i := range incidents {
		for _, c := range causes {
			d := incidents[i].Start.Sub(c.Start)
			if d < -time.Minute || d > time.Minute {
				continue
			}
			for _, t := range incidents[i].Targets {
				if t == c.Target {
					c := c
					incidents[i].Cause = &c
				}
			}
		}
	}
}
