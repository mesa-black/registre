package registre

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
	"strings"
	"time"
)

// ManifestLabel names the format, so that the bytes anchored for a day can
// never be read as something else.
const ManifestLabel = "registre-day/1"

// Manifest is what is sealed of a closed day: its file's bytes, and where the
// day sits in the chain. The head is the hash of its last line; since every
// line carries the hash of the one before, it stands for the whole journal up
// to that line, every earlier day included.
type Manifest struct {
	Format string `json:"format"`
	Day    string `json:"day"`
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Lines  int    `json:"lines"`
	Prev   string `json:"prev"`
	Head   string `json:"head"`
}

// ManifestPath is where the manifest of a day is written: one directory per
// day, which the seal and the proofs that date it share.
func ManifestPath(dir, day string) string {
	return filepath.Join(dir, day, "manifest.json")
}

// Manifests writes the manifest of every closed day (before today, UTC) that
// has none yet, after checking the whole chain. It never rewrites one: a
// manifest already anchored is evidence, and a journal that no longer matches
// it is for verify to report, not for this to paper over. It returns the
// paths written.
func Manifests(journal, out string, now time.Time) ([]string, error) {
	if _, _, err := Read(journal); err != nil {
		return nil, err
	}
	files, err := Files(journal)
	if err != nil {
		return nil, err
	}
	today := now.UTC().Format(time.DateOnly)
	var written []string
	for _, path := range files {
		day := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		if day >= today {
			continue
		}
		target := ManifestPath(out, day)
		if _, err := os.Stat(target); err == nil {
			continue
		} else if !errors.Is(err, fs.ErrNotExist) {
			return written, err
		}
		m, err := manifestOf(path)
		if err != nil {
			return written, err
		}
		m.Day = day
		m.File = filepath.ToSlash(path)
		data, err := json.MarshalIndent(m, "", "    ")
		if err != nil {
			return written, err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return written, err
		}
		if err := os.WriteFile(target, append(data, '\n'), 0o644); err != nil {
			return written, err
		}
		written = append(written, target)
	}
	return written, nil
}

func manifestOf(path string) (Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	sum := sha256.Sum256(data)
	lines := bytes.Split(bytes.TrimRight(data, "\n"), []byte("\n"))
	if len(lines) == 0 || len(lines[0]) == 0 {
		return Manifest{}, fmt.Errorf("%s: empty day", path)
	}
	var first Entry
	if err := json.Unmarshal(lines[0], &first); err != nil {
		return Manifest{}, err
	}
	return Manifest{
		Format: ManifestLabel,
		SHA256: hex.EncodeToString(sum[:]),
		Lines:  len(lines),
		Prev:   first.Prev,
		Head:   Hash(lines[len(lines)-1]),
	}, nil
}

// CheckManifests compares every manifest with the journal as it is: the
// file's bytes, its lines, where it sits in the chain. It returns the days
// that no longer match, with why.
func CheckManifests(journal, out string) (int, []string, error) {
	entries, err := os.ReadDir(out)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil, nil
	}
	if err != nil {
		return 0, nil, err
	}
	var problems []string
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		data, err := os.ReadFile(ManifestPath(out, e.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return n, problems, err
		}
		var want Manifest
		if err := json.Unmarshal(data, &want); err != nil || want.Format != ManifestLabel {
			problems = append(problems, e.Name()+": not a manifest")
			continue
		}
		n++
		day, err := time.Parse(time.DateOnly, want.Day)
		if err != nil || want.Day != e.Name() {
			problems = append(problems, e.Name()+": names another day")
			continue
		}
		got, err := manifestOf(DayFile(journal, day))
		if err != nil {
			problems = append(problems, e.Name()+": "+err.Error())
			continue
		}
		switch {
		case got.SHA256 != want.SHA256:
			problems = append(problems, e.Name()+": the day's file changed after it was sealed")
		case got.Lines != want.Lines || got.Prev != want.Prev || got.Head != want.Head:
			problems = append(problems, e.Name()+": the day's lines differ from the manifest")
		}
	}
	return n, problems, nil
}

// bitcoinTag marks a Bitcoin attestation in an OpenTimestamps proof: there
// once a block holds the proof, absent while the calendars still keep it.
var bitcoinTag = []byte{0x05, 0x88, 0x96, 0x0d, 0x73, 0xd7, 0x19, 0x01}

// Seals is what the page says of the sealed days: how many, and where the
// last one stands.
type Seals struct {
	Count    int
	Last     time.Time // the last sealed day; zero when none is
	Anchored bool      // its manifest's proof reached a Bitcoin block
	Signed   bool      // the owner's seal sits beside it
}

// ReadSeals looks at the days' directories, without checking them: verify
// does that.
func ReadSeals(dir string) Seals {
	var s Seals
	entries, err := os.ReadDir(dir)
	if err != nil {
		return s
	}
	for _, e := range entries {
		day, err := time.Parse(time.DateOnly, e.Name())
		if err != nil || !e.IsDir() {
			continue
		}
		if _, err := os.Stat(ManifestPath(dir, e.Name())); err != nil {
			continue
		}
		s.Count++
		if day.After(s.Last) {
			s.Last = day
			proof, _ := os.ReadFile(ManifestPath(dir, e.Name()) + ".ots")
			s.Anchored = bytes.Contains(proof, bitcoinTag)
			_, err := os.Stat(filepath.Join(dir, e.Name(), "seal.sig"))
			s.Signed = err == nil
		}
	}
	return s
}
