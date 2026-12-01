package scan

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ---- Unicode tag characters ------------------------------------------------

func isTag(r rune) bool { return r >= 0xE0000 && r <= 0xE007F }

// detectTags finds runs of Unicode tag characters and decodes the ASCII they
// carry. Subdivision flag emoji (black flag + tags) are left alone.
func detectTags(d *doc) []Finding {
	var out []Finding
	var prev rune
	for i := 0; i < len(d.raw); {
		r, size := utf8.DecodeRuneInString(d.raw[i:])
		if !isTag(r) {
			prev = r
			i += size
			continue
		}
		start := i
		var msg strings.Builder
		for i < len(d.raw) {
			r, size = utf8.DecodeRuneInString(d.raw[i:])
			if !isTag(r) {
				break
			}
			if r >= 0xE0020 && r <= 0xE007E {
				msg.WriteRune(r - 0xE0000)
			}
			i += size
		}
		if prev == 0x1F3F4 { // flag of England, Scotland, Wales...
			prev = 0
			continue
		}
		sev, note := classify(msg.String())
		text := Visible(msg.String(), MaxText)
		if text == "" {
			text = Visible(d.raw[start:i], MaxText)
		}
		out = append(out, Finding{
			Line: d.line(start), Detector: "unicode-tags", Severity: bump(sev),
			Note: join("invisible tag characters, decoded", note),
			Text: text, cuts: []cut{{start, i, ""}},
		})
		prev = 0
	}
	return out
}

// ---- Zero-width characters -------------------------------------------------

func isZeroWidth(r rune) bool {
	return r == 0x200B || r == 0x200C || r == 0x200D || r == 0x2060 || r == 0xFEFF
}

// A joiner next to a non-Latin character is ordinary typography: emoji
// sequences, Persian, Indic scripts.
func legitJoiner(prev, next rune) bool {
	ok := func(r rune) bool { return r >= 0x0300 && !isZeroWidth(r) && !unicode.IsSpace(r) }
	return ok(prev) || ok(next)
}

// detectZeroWidth reports zero-width characters line by line and tries to
// read them as binary steganography.
func detectZeroWidth(d *doc) []Finding {
	var out []Finding
	for ln, start := range d.lines {
		end := len(d.raw)
		if ln+1 < len(d.lines) {
			end = d.lines[ln+1]
		}
		line := d.raw[start:end]
		if strings.IndexFunc(line, isZeroWidth) < 0 {
			continue
		}
		var zw []rune
		var cuts []cut
		var prev rune
		for i := 0; i < len(line); {
			r, size := utf8.DecodeRuneInString(line[i:])
			var next rune
			if i+size < len(line) {
				next, _ = utf8.DecodeRuneInString(line[i+size:])
			}
			skip := !isZeroWidth(r) ||
				(r == 0xFEFF && start+i == 0) || // byte order mark
				((r == 0x200C || r == 0x200D) && legitJoiner(prev, next))
			if !skip {
				zw = append(zw, r)
				cuts = append(cuts, cut{start + i, start + i + size, ""})
			}
			prev = r
			i += size
		}
		if len(zw) == 0 {
			continue
		}
		f := Finding{Line: ln + 1, Detector: "zero-width", cuts: cuts}
		if msg, ok := decodeZeroWidth(zw); ok {
			sev, note := classify(msg)
			f.Severity = bump(sev)
			f.Note = join(fmt.Sprintf("%d zero-width characters, decoded as binary", len(zw)), note)
			f.Text = Visible(msg, MaxText)
		} else {
			f.Note = fmt.Sprintf("zero-width characters: %d", len(zw))
			f.Text = Visible(line, MaxText)
		}
		out = append(out, f)
	}
	return out
}

// decodeZeroWidth reads zero-width characters as bits: the two most common
// characters are 0 and 1, any other one separates groups. It succeeds only
// if the result is at least four printable ASCII characters.
func decodeZeroWidth(zw []rune) (string, bool) {
	if len(zw) < 16 {
		return "", false
	}
	count := map[rune]int{}
	for _, r := range zw {
		count[r]++
	}
	kinds := make([]rune, 0, len(count))
	for r := range count {
		kinds = append(kinds, r)
	}
	if len(kinds) < 2 {
		return "", false
	}
	sort.Slice(kinds, func(i, j int) bool {
		if count[kinds[i]] != count[kinds[j]] {
			return count[kinds[i]] > count[kinds[j]]
		}
		return kinds[i] < kinds[j]
	})
	a, b := kinds[0], kinds[1]

	var groups [][]rune // split on separators, if there are any
	cur := []rune{}
	for _, r := range zw {
		if r == a || r == b {
			cur = append(cur, r)
		} else if len(cur) > 0 {
			groups = append(groups, cur)
			cur = []rune{}
		}
	}
	if len(cur) > 0 {
		groups = append(groups, cur)
	}
	if len(groups) < 4 { // no separators: fixed 8-bit groups
		var all []rune
		for _, g := range groups {
			all = append(all, g...)
		}
		groups = nil
		for i := 0; i+8 <= len(all); i += 8 {
			groups = append(groups, all[i:i+8])
		}
	}
	for _, one := range []rune{a, b} {
		if msg, ok := bitsToText(groups, one); ok {
			return msg, true
		}
	}
	return "", false
}

func bitsToText(groups [][]rune, one rune) (string, bool) {
	var sb strings.Builder
	for _, g := range groups {
		if len(g) > 16 {
			return "", false
		}
		v := rune(0)
		for _, r := range g {
			v <<= 1
			if r == one {
				v |= 1
			}
		}
		if !(v >= 0x20 && v <= 0x7E) && v != '\n' && v != '\t' {
			return "", false
		}
		sb.WriteRune(v)
	}
	s := sb.String()
	return s, len(s) >= 4 && strings.IndexFunc(s, unicode.IsLetter) >= 0
}

// ---- Bidirectional controls ------------------------------------------------

func isBidi(r rune) bool {
	return (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069)
}

// detectBidi reports lines with bidirectional embedding, override or isolate
// controls ("Trojan Source"). On a line that has Hebrew or Arabic text they
// are usually honest, so the finding is only informational there.
func detectBidi(d *doc) []Finding {
	var out []Finding
	for ln, start := range d.lines {
		end := len(d.raw)
		if ln+1 < len(d.lines) {
			end = d.lines[ln+1]
		}
		line := d.raw[start:end]
		var cuts []cut
		rtl := false
		for i, r := range line {
			if isBidi(r) {
				cuts = append(cuts, cut{start + i, start + i + utf8.RuneLen(r), ""})
			}
			if unicode.In(r, unicode.Hebrew, unicode.Arabic) {
				rtl = true
			}
		}
		if len(cuts) == 0 {
			continue
		}
		f := Finding{Line: ln + 1, Detector: "bidi", Severity: Warn,
			Note: "bidirectional control characters reorder the displayed text",
			Text: Visible(line, MaxText), cuts: cuts}
		if rtl {
			f.Severity = Info
			f.Note = "bidirectional control characters next to right-to-left text"
		}
		out = append(out, f)
	}
	return out
}

// ---- Homoglyphs ------------------------------------------------------------

// Cyrillic and Greek letters that look like a Latin letter.
var confusable = map[rune]rune{
	'а': 'a', 'е': 'e', 'о': 'o', 'р': 'p', 'с': 'c', 'у': 'y', 'х': 'x',
	'і': 'i', 'ј': 'j', 'ѕ': 's', 'һ': 'h', 'ԁ': 'd', 'ԛ': 'q', 'ԝ': 'w',
	'А': 'A', 'В': 'B', 'Е': 'E', 'К': 'K', 'М': 'M', 'Н': 'H', 'О': 'O',
	'Р': 'P', 'С': 'C', 'Т': 'T', 'Х': 'X', 'І': 'I', 'Ј': 'J', 'Ѕ': 'S',
	'ο': 'o', 'α': 'a', 'ν': 'v', 'ρ': 'p', 'ι': 'i', 'κ': 'k',
	'Α': 'A', 'Β': 'B', 'Ε': 'E', 'Ζ': 'Z', 'Η': 'H', 'Ι': 'I', 'Κ': 'K',
	'Μ': 'M', 'Ν': 'N', 'Ο': 'O', 'Ρ': 'P', 'Τ': 'T', 'Υ': 'Y', 'Χ': 'X',
}

// detectHomoglyphs finds words in commands and URLs that mix Latin letters
// with look-alike Cyrillic or Greek ones. In Markdown only code and URLs are
// checked; other files are checked whole.
func detectHomoglyphs(d *doc) []Finding {
	var out []Finding
	for i := 0; i < len(d.raw); {
		r, size := utf8.DecodeRuneInString(d.raw[i:])
		if unicode.IsSpace(r) {
			i += size
			continue
		}
		start := i
		for i < len(d.raw) {
			r, size = utf8.DecodeRuneInString(d.raw[i:])
			if unicode.IsSpace(r) {
				break
			}
			i += size
		}
		token := d.raw[start:i]
		isURL := strings.Contains(token, "://")
		if d.kind == Markdown && !isURL && !d.inCode(start) {
			continue
		}
		cuts, shown := mixedScript(token, start)
		if len(cuts) == 0 {
			continue
		}
		ls := d.lines[d.line(start)-1]
		le := strings.IndexByte(d.raw[ls:], '\n')
		if le < 0 {
			le = len(d.raw) - ls
		}
		sev, note := classify(d.raw[ls : ls+le])
		f := Finding{Line: d.line(start), Detector: "homoglyph", Severity: Warn,
			Note: "look-alike letters from another script", Text: Visible(strings.Trim(shown, "`'\"()[]<>,;"), MaxText), cuts: cuts}
		if isURL || sev >= Warn {
			f.Severity = High
			f.Note = join(f.Note+" in a URL or command", note)
		}
		out = append(out, f)
	}
	return out
}

// mixedScript returns replacements for look-alike letters in the words of a
// token, and the token with those letters written as <U+XXXX>.
func mixedScript(token string, base int) ([]cut, string) {
	var cuts []cut
	var shown strings.Builder
	flush := func(word string, off int) {
		latin, foreign, other := 0, 0, 0
		for _, r := range word {
			switch {
			case unicode.Is(unicode.Latin, r):
				latin++
			case confusable[r] != 0:
				foreign++
			case unicode.IsLetter(r):
				other++
			}
		}
		hit := latin >= 2 && foreign > 0 && other == 0
		for i, r := range word {
			if hit && confusable[r] != 0 {
				cuts = append(cuts, cut{base + off + i, base + off + i + utf8.RuneLen(r), string(confusable[r])})
				fmt.Fprintf(&shown, "<U+%04X>", r)
			} else {
				shown.WriteRune(r)
			}
		}
	}
	wordStart := -1
	for i, r := range token {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if wordStart < 0 {
				wordStart = i
			}
			continue
		}
		if wordStart >= 0 {
			flush(token[wordStart:i], wordStart)
			wordStart = -1
		}
		shown.WriteRune(r)
	}
	if wordStart >= 0 {
		flush(token[wordStart:], wordStart)
	}
	return cuts, shown.String()
}
