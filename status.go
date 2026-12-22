package registre

import (
	"sort"
	"time"
)

// Day is one site's day: how many measurements, how many answered.
type Day struct {
	Date  time.Time
	Total int
	Up    int
}

// Share is the day's availability, 0 to 1; -1 when nothing was measured.
func (d Day) Share() float64 {
	if d.Total == 0 {
		return -1
	}
	return float64(d.Up) / float64(d.Total)
}

// Site is what the page says about one target.
type Site struct {
	Name     string
	URL      string
	Last     Entry
	Days     []Day // oldest first, one per day of the window
	Total    int   // over the window
	Up       int
	Measured int  // days of the window with at least one measurement
	Hybrid   bool // the last answer was X25519MLKEM768
}

// Share is the availability over the window, 0 to 1; -1 when nothing was measured.
func (s Site) Share() float64 {
	if s.Total == 0 {
		return -1
	}
	return float64(s.Up) / float64(s.Total)
}

// Incident is a run of failed measurements, from the first that failed to
// the first that answered again (End is zero while it lasts). Sites that went
// down and came back at the same instants share one incident: a fall of the
// whole platform reads as one line, not one per site.
type Incident struct {
	Targets []string
	Start   time.Time
	End     time.Time
	Count   int
	Error   string
	Cause   *Cause // written afterwards, see causes.go
}

// Duration of the incident; until now when it is still open.
func (i Incident) Duration(now time.Time) time.Duration {
	if i.End.IsZero() {
		return now.Sub(i.Start)
	}
	return i.End.Sub(i.Start)
}

// Summary is the whole page's data.
type Summary struct {
	Now       time.Time
	Head      string // hash of the journal's last line
	Entries   int
	Since     time.Time
	Window    int
	Sites     []Site
	Incidents []Incident // most recent first
	Hours     Hours
	Seals     Seals
}

// Hours are every site's measurements hour by hour (UTC) since the journal's
// first hour, for the page's gauge: it spreads any period over the strip's
// fixed number of cells.
type Hours struct {
	Start int64      `json:"start"` // the first hour, Unix seconds
	Sites [][][2]int `json:"sites"` // [site][hour] = {answered, measured}
}

// Summarize reads the entries over a window of days ending today (UTC).
func Summarize(entries []Entry, targets []Target, head string, now time.Time, window int) Summary {
	now = now.UTC()
	today := now.Truncate(24 * time.Hour)
	first := today.AddDate(0, 0, -(window - 1))
	s := Summary{Now: now, Head: head, Entries: len(entries), Window: window}
	if len(entries) > 0 {
		s.Since = entries[0].At
	}
	index := map[string]int{}
	for i, t := range targets {
		index[t.Name] = i
		site := Site{Name: t.Name, URL: t.URL, Days: make([]Day, window)}
		for d := range site.Days {
			site.Days[d].Date = first.AddDate(0, 0, d)
		}
		s.Sites = append(s.Sites, site)
	}
	if len(entries) > 0 {
		start := entries[0].At.UTC().Truncate(time.Hour)
		n := int(now.Truncate(time.Hour).Sub(start).Hours()) + 1
		s.Hours.Start = start.Unix()
		for range targets {
			s.Hours.Sites = append(s.Hours.Sites, make([][2]int, n))
		}
		for _, e := range entries {
			i, ok := index[e.Target]
			if h := int(e.At.UTC().Sub(start).Hours()); ok && h >= 0 && h < n {
				s.Hours.Sites[i][h][1]++
				if e.Up {
					s.Hours.Sites[i][h][0]++
				}
			}
		}
	}
	open := map[string]*Incident{}
	var incidents []Incident
	for _, e := range entries {
		i, ok := index[e.Target]
		if !ok {
			continue
		}
		site := &s.Sites[i]
		site.Last = e
		site.Hybrid = e.Up && e.Group == "X25519MLKEM768"
		if d := int(e.At.UTC().Truncate(24*time.Hour).Sub(first).Hours() / 24); d >= 0 && d < window {
			site.Days[d].Total++
			site.Total++
			if e.Up {
				site.Days[d].Up++
				site.Up++
			}
		}
		if inc := open[e.Target]; inc != nil {
			if e.Up {
				inc.End = e.At
				incidents = append(incidents, *inc)
				delete(open, e.Target)
			} else {
				inc.Count++
			}
		} else if !e.Up {
			open[e.Target] = &Incident{Targets: []string{e.Target}, Start: e.At, Count: 1, Error: e.Error}
		}
	}
	for _, t := range targets {
		if inc := open[t.Name]; inc != nil {
			incidents = append(incidents, *inc)
		}
	}
	for i := range s.Sites {
		for _, d := range s.Sites[i].Days {
			if d.Total > 0 {
				s.Sites[i].Measured++
			}
		}
	}
	incidents = merge(incidents)
	// Open ones on top, then the most recent first.
	sort.SliceStable(incidents, func(i, j int) bool {
		a, b := incidents[i], incidents[j]
		if a.End.IsZero() != b.End.IsZero() {
			return a.End.IsZero()
		}
		return a.Start.After(b.Start)
	})
	s.Incidents = incidents
	return s
}

// merge folds the incidents that started and ended at the same instants into
// one, keeping the targets' order.
func merge(in []Incident) []Incident {
	var out []Incident
	for _, inc := range in {
		folded := false
		for j := range out {
			if out[j].Start.Equal(inc.Start) && out[j].End.Equal(inc.End) {
				out[j].Targets = append(out[j].Targets, inc.Targets...)
				folded = true
				break
			}
		}
		if !folded {
			out = append(out, inc)
		}
	}
	return out
}
