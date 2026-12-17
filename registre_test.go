package registre

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 15, 23, 55, 0, 0, time.UTC)

func round(at time.Time, up ...bool) []Entry {
	names := []string{"a.example", "b.example"}
	var es []Entry
	for i, u := range up {
		e := Entry{At: at, Target: names[i], Up: u, Status: 200, Group: "X25519MLKEM768", TLS: "TLSv1.3"}
		if !u {
			e.Status, e.Error = 0, "timeout"
		}
		es = append(es, e)
	}
	return es
}

// A journal of three rounds across midnight: two day files.
func journal(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for i, up := range [][]bool{{true, true}, {true, false}, {true, true}} {
		if _, err := Append(dir, round(t0.Add(time.Duration(i)*5*time.Minute), up...)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestChainHoldsAcrossDays(t *testing.T) {
	dir := journal(t)
	files, _ := Files(dir)
	if len(files) != 2 {
		t.Fatalf("want 2 day files, got %v", files)
	}
	entries, head, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 6 || entries[0].Prev != Genesis {
		t.Fatalf("want 6 entries from genesis, got %d", len(entries))
	}
	if last, _ := Last(dir); last != head {
		t.Fatalf("Last %s and Read's head %s differ", last, head)
	}
}

// Every way of rewriting the past breaks the chain.
func TestRewritingIsDetected(t *testing.T) {
	cases := map[string]func([][]byte) [][]byte{
		"changed": func(ls [][]byte) [][]byte {
			ls[1] = bytes.Replace(ls[1], []byte(`"up":true`), []byte(`"up":false`), 1)
			return ls
		},
		"removed":  func(ls [][]byte) [][]byte { return append(ls[:0:0], ls[1:]...) },
		"inserted": func(ls [][]byte) [][]byte { return append([][]byte{ls[0]}, ls...) },
		"swapped":  func(ls [][]byte) [][]byte { ls[0], ls[1] = ls[1], ls[0]; return ls },
	}
	for name, rewrite := range cases {
		t.Run(name, func(t *testing.T) {
			dir := journal(t)
			files, _ := Files(dir)
			data, _ := os.ReadFile(files[0])
			lines := bytes.Split(bytes.TrimRight(data, "\n"), []byte("\n"))
			out := bytes.Join(rewrite(lines), []byte("\n"))
			if err := os.WriteFile(files[0], append(out, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
			_, _, err := Read(dir)
			var broken *Broken
			if !errors.As(err, &broken) {
				t.Fatalf("a %s line went unnoticed (err %v)", name, err)
			}
		})
	}
}

func TestAppendRefusesNothingButChainsAfterTheLast(t *testing.T) {
	dir := journal(t)
	before, _ := Last(dir)
	head, err := Append(dir, round(t0.Add(20*time.Minute), true, true))
	if err != nil {
		t.Fatal(err)
	}
	entries, h, err := Read(dir)
	if err != nil || h != head {
		t.Fatalf("chain after append: %v", err)
	}
	if entries[6].Prev != before {
		t.Fatal("the new line does not follow the old head")
	}
}

func TestIncidents(t *testing.T) {
	dir := journal(t)
	entries, head, _ := Read(dir)
	targets := []Target{{"a.example", "https://a.example/"}, {"b.example", "https://b.example/"}}
	s := Summarize(entries, targets, head, t0.Add(time.Hour), 3)
	if len(s.Incidents) != 1 {
		t.Fatalf("want one incident, got %+v", s.Incidents)
	}
	inc := s.Incidents[0]
	if len(inc.Targets) != 1 || inc.Targets[0] != "b.example" || inc.Count != 1 || inc.Duration(s.Now) != 5*time.Minute {
		t.Fatalf("wrong incident %+v", inc)
	}
	if b := s.Sites[1]; b.Total != 3 || b.Up != 2 || !b.Hybrid {
		t.Fatalf("wrong site b: %+v", b)
	}
}

func TestOpenIncidentOnTop(t *testing.T) {
	dir := journal(t)
	if _, err := Append(dir, round(t0.Add(30*time.Minute), false, true)); err != nil {
		t.Fatal(err)
	}
	entries, head, _ := Read(dir)
	targets := []Target{{"a.example", "https://a.example/"}, {"b.example", "https://b.example/"}}
	s := Summarize(entries, targets, head, t0.Add(40*time.Minute), 3)
	if len(s.Incidents) != 2 || !s.Incidents[0].End.IsZero() || s.Incidents[0].Targets[0] != "a.example" {
		t.Fatalf("the open incident should come first: %+v", s.Incidents)
	}
	if s.Sites[0].Last.Up {
		t.Fatal("a.example should read as down")
	}
}

func TestPage(t *testing.T) {
	dir := journal(t)
	entries, head, _ := Read(dir)
	targets := []Target{{"a.example", "https://a.example/"}, {"b.example", "https://b.example/"}}
	page, err := Page(Summarize(entries, targets, head, t0.Add(time.Hour), 3))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{head, "a.example", "Les pannes inscrites", "5 min", `target="_blank" rel="noopener"`, `id="mesures"`, `"sites":[[[`, "jauge.js"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

// The hours behind the gauge: one slot per hour from the journal's first,
// the answered and the measured in each.
func TestHours(t *testing.T) {
	dir := journal(t)
	entries, head, _ := Read(dir)
	targets := []Target{{"a.example", "https://a.example/"}, {"b.example", "https://b.example/"}}
	s := Summarize(entries, targets, head, t0.Add(2*time.Hour), 3)
	if s.Hours.Start != t0.Truncate(time.Hour).Unix() || len(s.Hours.Sites) != 2 || len(s.Hours.Sites[1]) != 3 {
		t.Fatalf("hours: %+v", s.Hours)
	}
	// 23:55 in the first hour, 00:00 and 00:05 in the second; b failed at 00:00.
	if s.Hours.Sites[1][0] != [2]int{1, 1} || s.Hours.Sites[1][1] != [2]int{1, 2} || s.Hours.Sites[1][2] != [2]int{0, 0} {
		t.Fatalf("b's hours: %v", s.Hours.Sites[1])
	}
}

// A closed day gets one manifest, never rewritten, and verify notices a day
// changed after it was sealed.
func TestManifests(t *testing.T) {
	dir := journal(t)
	out := t.TempDir()
	written, err := Manifests(dir, out, t0.Add(time.Hour))
	if err != nil || len(written) != 1 || !strings.HasSuffix(written[0], "2026-12-15/manifest.json") {
		t.Fatalf("want the manifest of the 15th only (the 16th is today): %v %v", written, err)
	}
	var m Manifest
	data, _ := os.ReadFile(written[0])
	if err := json.Unmarshal(data, &m); err != nil || m.Format != ManifestLabel || m.Lines != 2 || m.Prev != Genesis {
		t.Fatalf("manifest: %+v %v", m, err)
	}
	if again, _ := Manifests(dir, out, t0.AddDate(0, 0, 2)); len(again) != 1 || !strings.HasSuffix(again[0], "2026-12-16/manifest.json") {
		t.Fatalf("two days later, only the 16th is new: %v", again)
	}
	if n, problems, _ := CheckManifests(dir, out); n != 2 || len(problems) != 0 {
		t.Fatalf("check: %d %v", n, problems)
	}
	files, _ := Files(dir)
	f, _ := os.OpenFile(files[0], os.O_APPEND|os.O_WRONLY, 0o644)
	f.WriteString("\n")
	f.Close()
	if _, problems, _ := CheckManifests(dir, out); len(problems) != 1 || !strings.Contains(problems[0], "2026-12-15") {
		t.Fatalf("a sealed day changed went unnoticed: %v", problems)
	}
}

func TestReadSeals(t *testing.T) {
	dir := t.TempDir()
	for _, d := range []string{"2026-12-15", "2026-12-16"} {
		os.MkdirAll(dir+"/"+d, 0o755)
		os.WriteFile(ManifestPath(dir, d), []byte("{}"), 0o644)
	}
	os.WriteFile(ManifestPath(dir, "2026-12-15")+".ots", append([]byte("x"), bitcoinTag...), 0o644)
	os.WriteFile(ManifestPath(dir, "2026-12-16")+".ots", []byte("pending"), 0o644)
	s := ReadSeals(dir)
	if s.Count != 2 || s.Last.Format(time.DateOnly) != "2026-12-16" || s.Anchored || s.Signed {
		t.Fatalf("seals: %+v", s)
	}
	os.WriteFile(ManifestPath(dir, "2026-12-16")+".ots", bitcoinTag, 0o644)
	os.WriteFile(dir+"/2026-12-16/seal.sig", []byte("{}"), 0o644)
	if s := ReadSeals(dir); !s.Anchored || !s.Signed {
		t.Fatalf("anchored and signed: %+v", s)
	}
}

// A site's strip: one cell per day, the share after them, nothing fetched.
func TestStrip(t *testing.T) {
	dir := journal(t)
	entries, head, _ := Read(dir)
	targets := []Target{{"a.example", "https://a.example/"}, {"b.example", "https://b.example/"}}
	s := Summarize(entries, targets, head, t0.Add(time.Hour), 3)
	svg := string(Strip(s.Sites[1]))
	if strings.Count(svg, "<rect") != 3 || !strings.Contains(svg, `class="panne"`) || !strings.Contains(svg, "66,66") {
		t.Fatalf("strip: %s", svg)
	}
	for _, banned := range []string{"href", "<script", "@import", "url("} {
		if strings.Contains(svg, banned) {
			t.Errorf("the strip holds %q", banned)
		}
	}
}

func TestFrench(t *testing.T) {
	for d, want := range map[time.Duration]string{20 * time.Second: "moins d'une minute", 7 * time.Minute: "7 min", 2 * time.Hour: "2 h", 134 * time.Minute: "2 h 14 min"} {
		if got := durFr(d); got != want {
			t.Errorf("durFr(%v) = %q, want %q", d, got, want)
		}
	}
	if got := pct(0.99999); got != "99,99 %" {
		t.Errorf("pct rounds up: %q", got)
	}
}

func TestPlatformFallIsOneIncident(t *testing.T) {
	dir := journal(t)
	if _, err := Append(dir, round(t0.Add(15*time.Minute), false, false)); err != nil {
		t.Fatal(err)
	}
	if _, err := Append(dir, round(t0.Add(20*time.Minute), true, true)); err != nil {
		t.Fatal(err)
	}
	entries, head, _ := Read(dir)
	targets := []Target{{"a.example", "https://a.example/"}, {"b.example", "https://b.example/"}}
	s := Summarize(entries, targets, head, t0.Add(time.Hour), 3)
	if len(s.Incidents) != 2 || len(s.Incidents[0].Targets) != 2 {
		t.Fatalf("both sites down together should be one incident: %+v", s.Incidents)
	}
	if got := joinFr(s.Incidents[0].Targets); got != "a.example et b.example" {
		t.Fatalf("joinFr: %q", got)
	}
}
