// Command registre measures our sites from outside, keeps what they answered
// in a chained journal, checks that journal, and draws the status page, and
// beside it each site's strip (etat/<name>.svg) for the site's own footer.
//
//	registre probe  [--targets=targets.json] [--journal=journal] [--from=NAME]
//	registre verify [journal] [sceaux]
//	registre manifest [--journal=journal] [--out=sceaux]
//	registre site   [--targets=targets.json] [--journal=journal] [--sceaux=sceaux] [--out=site/index.html] [--days=90] [--causes=causes.json]
//
// Exit status: 0 when everything answered (probe) or the chain holds
// (verify); 1 when a site is down or the chain is broken; 2 on a usage error.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mesa-black/registre"
)

// Version is set at build time for a release.
var Version = "dev"

func main() {
	if len(os.Args) < 2 {
		usage()
	}
	switch os.Args[1] {
	case "probe":
		os.Exit(probe(os.Args[2:]))
	case "verify":
		os.Exit(verify(os.Args[2:]))
	case "site":
		os.Exit(site(os.Args[2:]))
	case "manifest":
		os.Exit(manifest(os.Args[2:]))
	case "version", "--version":
		fmt.Println(Version)
	default:
		usage()
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, "registre %s — the state of our sites, which cannot be rewritten.\n\n", Version)
	fmt.Fprintln(os.Stderr, "  registre probe  [--targets=targets.json] [--journal=journal] [--from=NAME]")
	fmt.Fprintln(os.Stderr, "  registre verify [journal] [sceaux]")
	fmt.Fprintln(os.Stderr, "  registre manifest [--journal=journal] [--out=sceaux]")
	fmt.Fprintln(os.Stderr, "  registre site   [--targets=targets.json] [--journal=journal] [--sceaux=sceaux] [--out=site/index.html] [--days=90] [--causes=causes.json]")
	os.Exit(2)
}

func probe(args []string) int {
	fs := flag.NewFlagSet("probe", flag.ExitOnError)
	targets := fs.String("targets", "targets.json", "the sites to measure")
	journal := fs.String("journal", "journal", "the journal's directory")
	from := fs.String("from", "", "where the probe runs, written in each line")
	_ = fs.Parse(args)
	ts, err := registre.LoadTargets(*targets)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	// The chain must hold before anything is added to it.
	if _, _, err := registre.Read(*journal); err != nil {
		fmt.Fprintln(os.Stderr, "journal:", err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	entries := make([]registre.Entry, len(ts))
	var wg sync.WaitGroup
	for i, t := range ts {
		wg.Go(func() { entries[i] = registre.Probe(ctx, t, *from) })
	}
	wg.Wait()
	// One instant for the whole round, in the targets' order: the chain stays
	// in time order whatever the order the answers came in.
	at := entries[0].At
	for _, e := range entries[1:] {
		if e.At.Before(at) {
			at = e.At
		}
	}
	down := 0
	for i := range entries {
		entries[i].At = at
		state := "up"
		if !entries[i].Up {
			state, down = "DOWN "+entries[i].Error, down+1
		}
		fmt.Printf("  %-26s %s\n", entries[i].Target, state)
	}
	head, err := registre.Append(*journal, entries)
	if err != nil {
		fmt.Fprintln(os.Stderr, "journal:", err)
		return 2
	}
	fmt.Printf("  head %s\n", head)
	if down > 0 {
		return 1
	}
	return 0
}

func verify(args []string) int {
	dir, sceaux := "journal", "sceaux"
	if len(args) > 0 {
		dir = args[0]
	}
	if len(args) > 1 {
		sceaux = args[1]
	}
	entries, head, err := registre.Read(dir)
	var broken *registre.Broken
	if errors.As(err, &broken) {
		fmt.Printf("✗ chain broken at %s\n", broken)
		return 1
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if len(entries) == 0 {
		fmt.Println("  the journal is empty")
		return 0
	}
	fmt.Printf("✓ %d measurements, from %s to %s, every line chained to the one before\n",
		len(entries), entries[0].At.Format(time.RFC3339), entries[len(entries)-1].At.Format(time.RFC3339))
	fmt.Printf("  head %s\n", head)
	// The days already sealed: each manifest must still describe its file.
	n, problems, err := registre.CheckManifests(dir, sceaux)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	for _, p := range problems {
		fmt.Printf("✗ %s\n", p)
	}
	if len(problems) > 0 {
		return 1
	}
	if n > 0 {
		fmt.Printf("✓ %d sealed day%s, each manifest matching its file\n", n, map[bool]string{true: "s"}[n > 1])
	}
	return 0
}

// manifest writes the manifest of every closed day that has none: what the
// nightly workflow anchors, and what the owner's key then signs.
func manifest(args []string) int {
	fs := flag.NewFlagSet("manifest", flag.ExitOnError)
	journal := fs.String("journal", "journal", "the journal's directory")
	out := fs.String("out", "sceaux", "where the days' seals live")
	_ = fs.Parse(args)
	written, err := registre.Manifests(*journal, *out, time.Now())
	var broken *registre.Broken
	if errors.As(err, &broken) {
		fmt.Printf("✗ chain broken at %s: nothing written\n", broken)
		return 1
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	for _, p := range written {
		fmt.Println(" ", p)
	}
	return 0
}

func site(args []string) int {
	fs := flag.NewFlagSet("site", flag.ExitOnError)
	targets := fs.String("targets", "targets.json", "the sites measured")
	journal := fs.String("journal", "journal", "the journal's directory")
	sceaux := fs.String("sceaux", "sceaux", "where the days' seals live")
	out := fs.String("out", "site/index.html", "where to write the page")
	days := fs.Int("days", 90, "days shown on each site's strip")
	causesPath := fs.String("causes", "causes.json", "why the incidents happened, written afterwards")
	_ = fs.Parse(args)
	causes, err := registre.LoadCauses(*causesPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	ts, err := registre.LoadTargets(*targets)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	entries, head, err := registre.Read(*journal)
	if err != nil {
		fmt.Fprintln(os.Stderr, "journal:", err)
		return 1
	}
	summary := registre.Summarize(entries, ts, head, time.Now(), *days)
	summary.Seals = registre.ReadSeals(*sceaux)
	registre.Explain(summary.Incidents, causes)
	page, err := registre.Page(summary)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	if err := os.WriteFile(*out, page, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	fmt.Println(" ", *out)
	// Each site's strip beside the page, for the site to show in its footer:
	// etat/<name>.svg.
	dir := filepath.Join(filepath.Dir(*out), "etat")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	for _, s := range summary.Sites {
		path := filepath.Join(dir, s.Name+".svg")
		if err := os.WriteFile(path, registre.Strip(s), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 2
		}
		fmt.Println(" ", path)
	}
	return 0
}
