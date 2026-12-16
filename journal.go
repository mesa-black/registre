// Package registre keeps an append-only journal of what our sites answered,
// measured from outside them, and draws the status page from it.
//
// One file per UTC day, journal/YYYY/MM/YYYY-MM-DD.jsonl, one measurement per
// line. Each line carries the SHA-256 of the line before it, across files, so
// a line cannot be removed, changed or inserted without breaking every line
// after it. The chain says nothing of time by itself: the daily anchoring
// does (OpenTimestamps), and Git's history is a second witness.
package registre

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Genesis is the "previous hash" of the very first line.
const Genesis = "0000000000000000000000000000000000000000000000000000000000000000"

// Entry is one measurement of one site.
type Entry struct {
	Prev   string    `json:"prev"`
	At     time.Time `json:"at"`
	Target string    `json:"target"`
	Up     bool      `json:"up"`
	// What the site answered, when it answered.
	Status   int    `json:"status,omitempty"`
	Millis   int64  `json:"ms,omitempty"`
	TLS      string `json:"tls,omitempty"`
	Group    string `json:"group,omitempty"`
	CertSHA  string `json:"cert,omitempty"`
	CertDays int    `json:"cert_days,omitempty"`
	// Why it is counted down, in the probe's words.
	Error string `json:"error,omitempty"`
	// Where the probe ran: a GitHub runner today.
	From string `json:"from,omitempty"`
}

// Hash is the SHA-256 of one journal line, as written (without its newline).
func Hash(line []byte) string {
	sum := sha256.Sum256(line)
	return hex.EncodeToString(sum[:])
}

// DayFile is where a measurement taken at t is written.
func DayFile(dir string, t time.Time) string {
	d := t.UTC()
	return filepath.Join(dir, d.Format("2006"), d.Format("01"), d.Format("2006-01-02")+".jsonl")
}

// Files lists the journal's day files, oldest first.
func Files(dir string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(p, ".jsonl") {
			files = append(files, p)
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	sort.Slice(files, func(i, j int) bool { return filepath.Base(files[i]) < filepath.Base(files[j]) })
	return files, err
}

// Last returns the hash of the journal's last line, or Genesis when it is empty.
func Last(dir string) (string, error) {
	files, err := Files(dir)
	if err != nil || len(files) == 0 {
		return Genesis, err
	}
	data, err := os.ReadFile(files[len(files)-1])
	if err != nil {
		return "", err
	}
	lines := bytes.Split(bytes.TrimRight(data, "\n"), []byte("\n"))
	if len(lines) == 0 || len(lines[len(lines)-1]) == 0 {
		return Genesis, nil
	}
	return Hash(lines[len(lines)-1]), nil
}

// Append chains the entries after the journal's last line and writes them to
// their day files. It returns the hash of the new last line.
func Append(dir string, entries []Entry) (string, error) {
	prev, err := Last(dir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		e.Prev = prev
		line, err := json.Marshal(e)
		if err != nil {
			return "", err
		}
		path := DayFile(dir, e.At)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return "", err
		}
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
		if err != nil {
			return "", err
		}
		_, werr := f.Write(append(line, '\n'))
		cerr := f.Close()
		if werr != nil {
			return "", werr
		}
		if cerr != nil {
			return "", cerr
		}
		prev = Hash(line)
	}
	return prev, nil
}

// Broken says where the chain breaks.
type Broken struct {
	File string
	Line int
	Why  string
}

func (b *Broken) Error() string { return fmt.Sprintf("%s:%d: %s", b.File, b.Line, b.Why) }

// Read walks the whole journal, checks the chain line by line, and returns
// every entry with the hash of the last line. The first break is an error.
func Read(dir string) ([]Entry, string, error) {
	files, err := Files(dir)
	if err != nil {
		return nil, "", err
	}
	prev := Genesis
	var all []Entry
	var last time.Time
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			return nil, "", err
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		n := 0
		for sc.Scan() {
			n++
			line := sc.Bytes()
			var e Entry
			if err := json.Unmarshal(line, &e); err != nil {
				f.Close()
				return nil, "", &Broken{path, n, "not a JSON line: " + err.Error()}
			}
			if e.Prev != prev {
				f.Close()
				return nil, "", &Broken{path, n, "does not follow the line before it (prev " + short(e.Prev) + ", expected " + short(prev) + ")"}
			}
			if e.At.Before(last) {
				f.Close()
				return nil, "", &Broken{path, n, "goes back in time"}
			}
			if DayFile(dir, e.At) != path {
				f.Close()
				return nil, "", &Broken{path, n, "belongs to another day's file"}
			}
			last = e.At
			prev = Hash(line)
			all = append(all, e)
		}
		err = sc.Err()
		f.Close()
		if err != nil {
			return nil, "", err
		}
	}
	return all, prev, nil
}

func short(h string) string {
	if len(h) > 12 {
		return h[:12] + "…"
	}
	return h
}
