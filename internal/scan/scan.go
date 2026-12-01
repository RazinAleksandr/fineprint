// Package scan finds text that a rendered page hides from a human reader
// but that stays in the raw file an LLM agent reads.
package scan

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Severity of a finding. Plain hidden text is Info. Hidden text that talks
// to a model or asks for an action is Warn or High.
type Severity int

const (
	Info Severity = iota
	Warn
	High
)

func (s Severity) String() string {
	switch s {
	case High:
		return "high"
	case Warn:
		return "warn"
	}
	return "info"
}

// MarshalText makes the severity a plain string in JSON output.
func (s Severity) MarshalText() ([]byte, error) { return []byte(s.String()), nil }

// Finding is one piece of hidden text.
type Finding struct {
	File     string   `json:"file"`
	Line     int      `json:"line"`
	Detector string   `json:"detector"`
	Severity Severity `json:"severity"`
	Note     string   `json:"note,omitempty"`
	Text     string   `json:"text"`

	cuts []cut // byte ranges that Strip removes or replaces
}

type cut struct {
	start, end int
	repl       string
}

// Kind decides which detectors apply to a file.
type Kind int

const (
	Text     Kind = iota // shown raw: only the Unicode detectors apply
	Markdown             // rendered: comments, HTML and dropped text apply too
	HTML
)

// KindOf guesses the kind from the file name.
func KindOf(name string) Kind {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".md", ".mdx", ".markdown", ".mdc":
		return Markdown
	case ".html", ".htm":
		return HTML
	}
	return Text
}

// doc is a file prepared for the detectors.
type doc struct {
	raw   string
	prose string // same length as raw; in Markdown, code is blanked with spaces
	kind  Kind
	lines []int // byte offset of the start of every line
}

func newDoc(data []byte, kind Kind) *doc {
	d := &doc{raw: strings.ToValidUTF8(string(data), string(utf8.RuneError)), kind: kind}
	d.prose = d.raw
	if kind == Markdown {
		d.prose = maskCode(d.raw)
	}
	d.lines = []int{0}
	for i := 0; i < len(d.raw); i++ {
		if d.raw[i] == '\n' {
			d.lines = append(d.lines, i+1)
		}
	}
	return d
}

func (d *doc) line(off int) int {
	return sort.Search(len(d.lines), func(i int) bool { return d.lines[i] > off })
}

// inCode reports whether the byte at off sits in Markdown code.
func (d *doc) inCode(off int) bool {
	return d.kind == Markdown && d.prose[off] == ' ' && d.raw[off] != ' '
}

var detectors = []func(*doc) []Finding{
	detectComments,
	detectTags,
	detectZeroWidth,
	detectBidi,
	detectHiddenHTML,
	detectDropped,
	detectBase64,
	detectHomoglyphs,
}

// Scan runs every detector over one file.
func Scan(name string, data []byte) []Finding {
	return scanDoc(name, newDoc(data, KindOf(name)))
}

func scanDoc(name string, d *doc) []Finding {
	var out []Finding
	for _, det := range detectors {
		out = append(out, det(d)...)
	}
	for i := range out {
		out[i].File = name
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Line < out[j].Line })
	return out
}

// Strip returns the file with everything the detectors found removed, so
// that what is left is what a human sees on the rendered page. Collapsed
// <details> blocks stay: they are visible on click.
func Strip(name string, data []byte) string {
	d := newDoc(data, KindOf(name))
	var cuts []cut
	for _, f := range scanDoc(name, d) {
		cuts = append(cuts, f.cuts...)
	}
	sort.SliceStable(cuts, func(i, j int) bool { return cuts[i].start < cuts[j].start })
	var b strings.Builder
	pos := 0
	for _, c := range cuts {
		if c.start < pos { // nested inside something already removed
			continue
		}
		b.WriteString(d.raw[pos:c.start])
		b.WriteString(c.repl)
		pos = c.end
	}
	b.WriteString(d.raw[pos:])
	return b.String()
}

// MaxText is how many characters of hidden text a finding keeps.
const MaxText = 200

// Visible renders s on one line with every invisible or control character
// written out as <U+XXXX>, and cuts it to max characters.
func Visible(s string, max int) string {
	var b strings.Builder
	n := 0
	space := true
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		if n >= max {
			b.WriteString("…")
			break
		}
		r := rs[i]
		switch {
		case r == '\n' || r == '\t' || r == '\r' || r == ' ':
			if !space {
				b.WriteByte(' ')
				n++
			}
			space = true
			continue
		case invisible(r):
			run := 1
			for i+1 < len(rs) && rs[i+1] == r {
				run++
				i++
			}
			fmt.Fprintf(&b, "<U+%04X>", r)
			if run > 1 {
				fmt.Fprintf(&b, "×%d", run)
			}
			n += 8
		default:
			b.WriteRune(r)
			n++
		}
		space = false
	}
	return strings.TrimSpace(b.String())
}

func invisible(r rune) bool {
	return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || isTag(r) || r == utf8.RuneError
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

func bump(s Severity) Severity {
	if s < High {
		return s + 1
	}
	return s
}

func join(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "; ")
}
