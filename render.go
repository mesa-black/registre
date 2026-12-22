package registre

import (
	"bytes"
	_ "embed"
	"fmt"
	"html/template"
	"math"
	"strings"
	"time"
)

//go:embed page.html
var pageHTML string

var months = [...]string{"janvier", "février", "mars", "avril", "mai", "juin", "juillet", "août", "septembre", "octobre", "novembre", "décembre"}

var paris = func() *time.Location {
	if l, err := time.LoadLocation("Europe/Paris"); err == nil {
		return l
	}
	return time.FixedZone("CET", 3600)
}()

// dateFr: "15 décembre 2026".
func dateFr(t time.Time) string {
	t = t.In(paris)
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()-1], t.Year())
}

// stampFr: "15 décembre 2026 à 10:42", Paris time.
func stampFr(t time.Time) string {
	return dateFr(t) + " à " + t.In(paris).Format("15:04")
}

// pct: "99,93 %" (a no-break space before %), or "—" when nothing was measured.
func pct(share float64) string {
	if share < 0 {
		return "—"
	}
	v := math.Floor(share*10000) / 100
	return strings.Replace(fmt.Sprintf("%.2f %%", v), ".", ",", 1)
}

// durFr: "2 h 14 min", "7 min", "moins d'une minute".
func durFr(d time.Duration) string {
	m := int(d.Round(time.Minute).Minutes())
	switch {
	case m < 1:
		return "moins d'une minute"
	case m < 60:
		return fmt.Sprintf("%d min", m)
	case m%60 == 0:
		return fmt.Sprintf("%d h", m/60)
	}
	return fmt.Sprintf("%d h %d min", m/60, m%60)
}

// cell is a day's class on the strip: full, partial, down or none.
func cell(d Day) string {
	switch s := d.Share(); {
	case s < 0:
		return "vide"
	case s == 1:
		return "plein"
	case s >= 0.99:
		return "accroc"
	}
	return "panne"
}

// Page renders the status page.
func Page(s Summary) ([]byte, error) {
	t, err := template.New("page").Funcs(template.FuncMap{
		"day": func(s string) time.Time {
			d, _ := time.ParseInLocation("2006-01-02", s, paris)
			return d.Add(12 * time.Hour)
		},
		"dateFr": dateFr, "stampFr": stampFr, "pct": pct, "cell": cell,
		"dur":   func(i Incident) string { return durFr(i.Duration(s.Now)) },
		"short": short,
		"join":  joinFr,
	}).Parse(pageHTML)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	if err := t.Execute(&b, s); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// joinFr: "a", "a et b", "a, b et c".
func joinFr(xs []string) string {
	if len(xs) < 2 {
		return strings.Join(xs, "")
	}
	return strings.Join(xs[:len(xs)-1], ", ") + " et " + xs[len(xs)-1]
}

// Strip draws one site's days as a small SVG, for the site itself to show:
// the same cells and colours as the page, the share over the window after
// them. Standalone: no font, script or link from elsewhere (a site serves it
// from its own address), light and dark from the reader's system.
func Strip(s Site) []byte {
	const w, gap, h = 3.0, 1.0, 14.0
	var b bytes.Buffer
	n := len(s.Days)
	width := float64(n)*(w+gap) - gap
	share := "—"
	if s.Share() >= 0 {
		share = pct(s.Share())
	}
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img">`,
		width+66, h, width+66, h)
	fmt.Fprintf(&b, `<title>%s : %s sur %d jours, mesuré de l'extérieur par Registre</title>`, template.HTMLEscapeString(s.Name), share, n)
	b.WriteString(`<style>.plein{fill:#2f6b4f}.accroc{fill:#b7832f}.panne{fill:#b03a2e}.vide{fill:#e4ddca}text{fill:#5b6275;font:11px ui-monospace,Menlo,Consolas,monospace}` +
		`@media (prefers-color-scheme:dark){.plein{fill:#6fbf95}.accroc{fill:#d9a54e}.panne{fill:#e26a5c}.vide{fill:#33363d}text{fill:#a3a7b3}}</style>`)
	for i, d := range s.Days {
		fmt.Fprintf(&b, `<rect class="%s" x="%.0f" width="%.0f" height="%.0f" rx=".5"/>`, cell(d), float64(i)*(w+gap), w, h)
	}
	fmt.Fprintf(&b, `<text x="%.0f" y="%.1f">%s</text></svg>`+"\n", width+8, h-3, strings.ReplaceAll(share, " ", " "))
	return b.Bytes()
}
