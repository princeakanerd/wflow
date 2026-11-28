package evaluation

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"pehli-saans/backend/internal/speech"
	"pehli-saans/backend/internal/ward"
)

// A held-out set of consented human recordings [BFR-HRE-01–03]. The manifest
// describes each clip; a lock file pins the manifest's hash so the set is
// frozen: evaluation refuses a changed set until it is re-frozen on purpose,
// and training refuses any text that appears in it.

const (
	ManifestSchema = "pehli-saans-recordings"
	ManifestFile   = "manifest.json"
	LockFile       = "recordings.lock"
)

// Manifest lists the clips of one recording set.
type Manifest struct {
	Schema  string `json:"schema"`
	Version int    `json:"version"`
	Clips   []Clip `json:"clips"`
}

// Clip is one recording. Unknown fields are refused when the manifest is
// read, so no free-text field can carry a patient identifier.
type Clip struct {
	ID     string `json:"id"`
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Locale string `json:"locale"`
	// Case names a scripted case (Cases or LanguageCases for Locale).
	Case string `json:"case"`
	// Speaker is a pseudonym such as "spk-07"; never a name.
	Speaker     string      `json:"speaker"`
	Consent     Consent     `json:"consent"`
	Environment Environment `json:"environment"`
	// Synthetic marks fixture clips that are not human speech. Reports
	// count them separately so they are never mistaken for field evidence.
	Synthetic bool `json:"synthetic,omitempty"`
}

// Consent references the signed form kept outside the repository.
type Consent struct {
	RecordID string   `json:"recordId"`
	Scope    []string `json:"scope"` // must include "evaluation"
	Date     string   `json:"date"`  // YYYY-MM-DD
}

// Environment describes where and how the clip was recorded.
type Environment struct {
	Room   string `json:"room"`   // labour_room, ward, quiet_room
	Noise  string `json:"noise"`  // quiet, moderate, loud
	Device string `json:"device"` // e.g. "android-phone", "usb-headset"
}

// Lock pins a frozen manifest.
type Lock struct {
	ManifestSHA256 string   `json:"manifestSha256"`
	Clips          int      `json:"clips"`
	FrozenAt       string   `json:"frozenAt"`
	History        []string `json:"history"` // one line per (re)freeze: date, hash, reason
}

var (
	pseudonym   = regexp.MustCompile(`^spk-[a-z0-9]{2,12}$`)
	clipID      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,63}$`)
	hexSHA      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	isoDate     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	rooms       = []string{"labour_room", "ward", "quiet_room"}
	noiseLevels = []string{"quiet", "moderate", "loud"}
)

// CaseFor finds a scripted case by locale and ID.
func CaseFor(locale, id string) (Case, bool) {
	all := Cases()
	if locale != "hi-IN" && locale != "en-IN" {
		all = LanguageCases(locale)
	}
	for _, c := range all {
		if c.ID == id && c.Locale == locale {
			return c, true
		}
	}
	return Case{}, false
}

// ReadManifest parses dir/manifest.json without touching the audio, for
// tools that need only the scripts (the trainer's overlap check).
func ReadManifest(dir string) (Manifest, []byte, error) {
	raw, err := os.ReadFile(filepath.Join(dir, ManifestFile))
	if err != nil {
		return Manifest{}, nil, err
	}
	var m Manifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return Manifest{}, nil, fmt.Errorf("manifest: %w", err)
	}
	return m, raw, nil
}

// LoadManifest reads and validates dir/manifest.json, including every
// clip's file hash. It returns all problems, not just the first.
func LoadManifest(dir string) (Manifest, []byte, error) {
	m, raw, err := ReadManifest(dir)
	if err != nil {
		return m, raw, err
	}
	var problems []string
	bad := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }
	if m.Schema != ManifestSchema || m.Version != 1 {
		bad("schema must be %q version 1", ManifestSchema)
	}
	seen := map[string]bool{}
	for i, c := range m.Clips {
		where := fmt.Sprintf("clip %d (%s)", i, c.ID)
		switch {
		case !clipID.MatchString(c.ID):
			bad("%s: id must be lower-case letters, digits and hyphens", where)
		case seen[c.ID]:
			bad("%s: duplicate id", where)
		}
		seen[c.ID] = true
		if !pseudonym.MatchString(c.Speaker) {
			bad("%s: speaker must be a pseudonym like spk-07", where)
		}
		if c.Consent.RecordID == "" || !slices.Contains(c.Consent.Scope, "evaluation") || !isoDate.MatchString(c.Consent.Date) {
			bad("%s: consent needs a record ID, an \"evaluation\" scope and a YYYY-MM-DD date", where)
		}
		if !slices.Contains(rooms, c.Environment.Room) || !slices.Contains(noiseLevels, c.Environment.Noise) || c.Environment.Device == "" {
			bad("%s: environment room must be one of %v, noise one of %v, and device set", where, rooms, noiseLevels)
		}
		if _, ok := CaseFor(c.Locale, c.Case); !ok {
			bad("%s: no scripted case %q for %s", where, c.Case, c.Locale)
		}
		if filepath.IsAbs(c.File) || strings.Contains(c.File, "..") || filepath.Ext(c.File) != ".wav" {
			bad("%s: file must be a relative .wav path inside the set", where)
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, c.File))
		if err != nil {
			bad("%s: %v", where, err)
			continue
		}
		sum := sha256.Sum256(data)
		if !hexSHA.MatchString(c.SHA256) || hex.EncodeToString(sum[:]) != c.SHA256 {
			bad("%s: sha256 does not match the file", where)
		}
	}
	if len(problems) > 0 {
		return m, raw, errors.New(strings.Join(problems, "\n"))
	}
	return m, raw, nil
}

func manifestHash(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ErrNotFrozen means the manifest differs from its lock.
var ErrNotFrozen = errors.New("the recording set changed since it was frozen; review the change and re-freeze with a reason")

// CheckFrozen verifies the manifest against dir/recordings.lock.
func CheckFrozen(dir string, raw []byte) (Lock, error) {
	data, err := os.ReadFile(filepath.Join(dir, LockFile))
	if err != nil {
		return Lock{}, fmt.Errorf("%w (no lock file: freeze the set first)", ErrNotFrozen)
	}
	var lock Lock
	if err := json.Unmarshal(data, &lock); err != nil {
		return Lock{}, err
	}
	if lock.ManifestSHA256 != manifestHash(raw) {
		return lock, ErrNotFrozen
	}
	return lock, nil
}

// Freeze writes or replaces the lock. A re-freeze needs a reason, which is
// kept in the lock's history.
func Freeze(dir string, raw []byte, clips int, reason string, now time.Time) (Lock, error) {
	var lock Lock
	if data, err := os.ReadFile(filepath.Join(dir, LockFile)); err == nil {
		if err := json.Unmarshal(data, &lock); err != nil {
			return Lock{}, err
		}
		if strings.TrimSpace(reason) == "" {
			return Lock{}, errors.New("re-freezing an existing set needs a reason")
		}
	}
	if reason == "" {
		reason = "initial freeze"
	}
	lock.ManifestSHA256, lock.Clips, lock.FrozenAt = manifestHash(raw), clips, now.UTC().Format(time.RFC3339)
	lock.History = append(lock.History, fmt.Sprintf("%s %s %s", lock.FrozenAt, lock.ManifestSHA256[:12], reason))
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return Lock{}, err
	}
	return lock, os.WriteFile(filepath.Join(dir, LockFile), append(data, '\n'), 0o644)
}

// HeldOutTranscripts returns what the recogniser heard from human clips,
// normalised, so a trainer can refuse to learn from them. Scripted phrases
// are shared with the grammar by design; the leak to prevent is copying
// evaluation transcripts into the corpus.
func HeldOutTranscripts(results []HumanResult) map[string]string {
	out := map[string]string{}
	for _, r := range results {
		if !r.Synthetic && strings.TrimSpace(r.Heard) != "" {
			out[NormaliseText(r.Heard)] = r.Clip
		}
	}
	return out
}

// Overlap returns the training texts that appear in a held-out set.
func Overlap(train []string, held map[string]string) []string {
	var out []string
	for _, t := range train {
		if clip, ok := held[NormaliseText(t)]; ok {
			out = append(out, fmt.Sprintf("%q (held out as %s)", t, clip))
		}
	}
	return out
}

// NormaliseText lower-cases and strips punctuation for overlap checks.
func NormaliseText(s string) string {
	s = strings.ToLower(s)
	s = strings.Map(func(r rune) rune {
		if strings.ContainsRune(",.?!।;:\"'", r) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// HumanResult is one scored clip.
type HumanResult struct {
	Clip        string  `json:"clip"`
	Locale      string  `json:"locale"`
	Case        string  `json:"case"`
	Speaker     string  `json:"speaker"`
	Room        string  `json:"room"`
	Noise       string  `json:"noise"`
	Synthetic   bool    `json:"synthetic"`
	Heard       string  `json:"heard"`
	Intent      string  `json:"intent"`
	Outcome     string  `json:"outcome"`
	Detail      string  `json:"detail,omitempty"`
	Confidence  float64 `json:"confidence,omitempty"`
	LatencyMs   int64   `json:"latencyMs"`
	EngineError string  `json:"engineError,omitempty"`
}

// EvaluateRecordings transcribes and scores every clip of a frozen set.
func EvaluateRecordings(ctx context.Context, dir string, stt speech.Transcriber, now ward.Instant) ([]HumanResult, error) {
	m, raw, err := LoadManifest(dir)
	if err != nil {
		return nil, err
	}
	if _, err := CheckFrozen(dir, raw); err != nil {
		return nil, err
	}
	var out []HumanResult
	for _, c := range m.Clips {
		sc, _ := CaseFor(c.Locale, c.Case)
		audio, err := os.ReadFile(filepath.Join(dir, c.File))
		if err != nil {
			return nil, err
		}
		r := HumanResult{Clip: c.ID, Locale: c.Locale, Case: c.Case, Speaker: c.Speaker, Room: c.Environment.Room,
			Noise: c.Environment.Noise, Synthetic: c.Synthetic}
		start := time.Now()
		t, err := stt.Transcribe(ctx, audio, "audio/wav", c.Locale)
		r.LatencyMs = time.Since(start).Milliseconds()
		if err != nil {
			r.EngineError, r.Outcome = err.Error(), Missed
		} else {
			cmd := speech.InterpretLocale(t.Transcript, c.Locale, now, speech.Options{Speech: true, Confidence: t.Confidence})
			r.Heard, r.Intent = t.Transcript, cmd.Intent
			if t.Confidence != nil {
				r.Confidence = *t.Confidence
			}
			r.Outcome, r.Detail = Score(sc, cmd)
		}
		out = append(out, r)
	}
	return out, nil
}

// HumanReport renders results as markdown, human and synthetic apart.
func HumanReport(results []HumanResult, model string) string {
	var b strings.Builder
	b.WriteString("# Human-recording evaluation\n\n")
	fmt.Fprintf(&b, "Generated by `make eval-human` on %s with `%s`. Clips come from the frozen, consented set described in docs/RECORDING_PROTOCOL.md and are scored by the same safety outcomes as the synthetic evaluation.\n\n",
		time.Now().Format("2 January 2006"), model)
	for _, synthetic := range []bool{false, true} {
		title := "Human clips"
		if synthetic {
			title = "Synthetic fixture clips (pipeline check only, not evidence)"
		}
		counts, total := map[string]int{}, 0
		byLocale := map[string][2]int{}
		for _, r := range results {
			if r.Synthetic != synthetic {
				continue
			}
			total++
			counts[r.Outcome]++
			v := byLocale[r.Locale]
			v[0]++
			if r.Outcome == Exact {
				v[1]++
			}
			byLocale[r.Locale] = v
		}
		fmt.Fprintf(&b, "## %s\n\n", title)
		if total == 0 {
			b.WriteString("None yet.\n\n")
			continue
		}
		critical := 0
		for o, n := range counts {
			if Critical(o) {
				critical += n
			}
		}
		fmt.Fprintf(&b, "%d clips, %d exact, **%d critical**.\n\n| Locale | Clips | Exact |\n|---|---|---|\n", total, counts[Exact], critical)
		locales := []string{}
		for l := range byLocale {
			locales = append(locales, l)
		}
		slices.Sort(locales)
		for _, l := range locales {
			fmt.Fprintf(&b, "| %s | %d | %d |\n", l, byLocale[l][0], byLocale[l][1])
		}
		b.WriteString("\n| Clip | Case | Room/noise | Heard | Outcome |\n|---|---|---|---|---|\n")
		for _, r := range results {
			if r.Synthetic == synthetic {
				fmt.Fprintf(&b, "| %s | %s | %s/%s | %s | %s %s |\n", r.Clip, r.Case, r.Room, r.Noise, r.Heard, r.Outcome, r.Detail)
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}
