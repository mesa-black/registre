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
