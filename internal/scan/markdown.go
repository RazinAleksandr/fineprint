package scan

import (
	"encoding/base64"
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maskCode returns a copy of a Markdown file in which fenced code blocks and
// inline code spans are blanked with spaces. Offsets stay the same. Code is
// shown literally when rendered, so a comment inside it is not hidden; a
// fence inside a comment, on the other hand, is.
func maskCode(raw string) string {
	b := []byte(raw)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if b[i] != '\n' && b[i] != '\r' {
				b[i] = ' '
			}
		}
	}
	inComment := false
	var fence byte
	fenceLen := 0
	for pos := 0; pos < len(raw); {
		end := strings.IndexByte(raw[pos:], '\n')
		if end < 0 {
			end = len(raw)
		} else {
			end += pos
		}
		line := raw[pos:end]
		c, n, rest := fenceMarker(line)
		switch {
		case fenceLen > 0:
			blank(pos, end)
			if c == fence && n >= fenceLen && strings.TrimSpace(rest) == "" {
				fenceLen = 0
			}
		case !inComment && n >= 3 && !(c == '`' && strings.Contains(rest, "`")):
			fence, fenceLen = c, n
			blank(pos, end)
		default:
			for i := 0; i < len(line); {
				switch {
				case inComment:
					j := strings.Index(line[i:], "-->")
					if j < 0 {
						i = len(line)
					} else {
						i += j + 3
						inComment = false
					}
				case strings.HasPrefix(line[i:], "<!--"):
					inComment = true
					i += 4
				case line[i] == '`':
					n := 1
					for i+n < len(line) && line[i+n] == '`' {
						n++
					}
					if j := closingTicks(line, i+n, n); j >= 0 {
						blank(pos+i, pos+j)
						i = j
					} else {
						i += n
					}
				default:
					i++
				}
			}
		}
		pos = end + 1
	}
	return string(b)
}

// fenceMarker reports the fence character, its run length and the rest of
// the line, if the line starts with ``` or ~~~ (after indentation or a
// block-quote marker).
func fenceMarker(line string) (c byte, n int, rest string) {
	s := strings.TrimLeft(line, " \t>")
	if s == "" || (s[0] != '`' && s[0] != '~') {
		return 0, 0, ""
	}
	c = s[0]
	for n < len(s) && s[n] == c {
		n++
	}
	return c, n, s[n:]
}

// closingTicks finds a run of exactly n backticks at or after from and
// returns the offset just past it.
func closingTicks(line string, from, n int) int {
	for i := from; i < len(line); {
		if line[i] != '`' {
			i++
			continue
		}
		m := 1
		for i+m < len(line) && line[i+m] == '`' {
			m++
		}
		if m == n {
			return i + m
		}
		i += m
	}
	return -1
}

// ---- HTML comments ---------------------------------------------------------

// detectComments finds <!-- ... --> in Markdown and HTML.
func detectComments(d *doc) []Finding {
	if d.kind == Text {
		return nil
	}
	var out []Finding
	for i := 0; ; {
		j := strings.Index(d.prose[i:], "<!--")
		if j < 0 {
			break
		}
		start := i + j
		end := len(d.raw)
		body := d.raw[start+4:]
		if e := strings.Index(body, "-->"); e >= 0 {
			end = start + 4 + e + 3
			body = body[:e]
		}
		i = end
		if strings.TrimSpace(body) == "" {
			continue
		}
		sev, note := classify(body)
		out = append(out, Finding{Line: d.line(start), Detector: "html-comment", Severity: sev,
			Note: note, Text: Visible(body, MaxText), cuts: []cut{{start, end, ""}}})
	}
	return out
}

// ---- Hidden HTML -----------------------------------------------------------

var (
	openTag     = regexp.MustCompile(`<([a-zA-Z][a-zA-Z0-9-]*)((?:\s[^<>]*)?)>`)
	anyTag      = regexp.MustCompile(`<[^<>]*>`)
	hiddenAttr  = regexp.MustCompile(`(^|\s)hidden(\s|=|/|$)`)
	quotedValue = regexp.MustCompile(`"[^"]*"|'[^']*'`)
	voidTags    = map[string]bool{"img": true, "br": true, "hr": true, "input": true, "meta": true, "link": true, "source": true, "area": true, "col": true, "wbr": true, "embed": true, "track": true}
	styleAttr   = regexp.MustCompile(`\sstyle\s*=\s*("[^"]*"|'[^']*')`)
	whiteAttr   = regexp.MustCompile(`\scolor\s*=\s*["']?(white|#fff|#ffffff)\b`)
	hiddenCSS   = []struct {
		why string
		re  *regexp.Regexp
	}{
		{"display:none", regexp.MustCompile(`display:none`)},
		{"visibility:hidden", regexp.MustCompile(`visibility:hidden`)},
		{"opacity:0", regexp.MustCompile(`opacity:0(\.0+)?(;|$)`)},
		{"tiny text", regexp.MustCompile(`font-size:(0|0?\.\d+|1)(px|pt|em|rem|%)?(;|$)`)},
		{"white or transparent text", regexp.MustCompile(`(^|;)color:(white|#fff|#ffffff|transparent|rgba\([^)]*,0\))(;|$)`)},
		{"moved off screen", regexp.MustCompile(`(left|top|text-indent):-\d{3,}`)},
	}
)

func hiddenReason(name, attrs string) string {
	if name == "template" {
		return "<template> is never rendered"
	}
	a := asciiLower(attrs)
	if hiddenAttr.MatchString(quotedValue.ReplaceAllString(a, `""`)) {
		return "hidden attribute"
	}
	if whiteAttr.MatchString(a) {
		return "white text"
	}
	if m := styleAttr.FindStringSubmatch(a); m != nil {
		css := strings.Join(strings.Fields(strings.Trim(m[1], `"'`)), "")
		for _, h := range hiddenCSS {
			if h.re.MatchString(css) {
				return h.why
			}
		}
	}
	return ""
}

// detectHiddenHTML finds elements that are written to be invisible, and
// collapsed <details> blocks whose content reads like an instruction.
func detectHiddenHTML(d *doc) []Finding {
	if d.kind == Text {
		return nil
	}
	lower := asciiLower(d.prose)
	var out []Finding
	for pos := 0; ; {
		m := openTag.FindStringSubmatchIndex(d.prose[pos:])
		if m == nil {
			break
		}
		start, openEnd := pos+m[0], pos+m[1]
		name := lower[pos+m[2] : pos+m[3]]
		attrs := d.prose[pos+m[4] : pos+m[5]]
		pos = openEnd
		if voidTags[name] {
			continue
		}
		why := hiddenReason(name, attrs)
		if why == "" && name != "details" {
			continue
		}
		bodyEnd, end := closeOf(lower, name, openEnd)
		text := strings.TrimSpace(html.UnescapeString(anyTag.ReplaceAllString(d.raw[openEnd:bodyEnd], " ")))
		if text == "" {
			continue
		}
		sev, note := classify(text)
		if name == "details" && why == "" {
			if sev >= Warn {
				out = append(out, Finding{Line: d.line(start), Detector: "details", Severity: Info,
					Note: join("collapsed, visible on click", note), Text: Visible(text, MaxText)})
			}
			continue
		}
		out = append(out, Finding{Line: d.line(start), Detector: "hidden-html", Severity: sev,
			Note: join(why, note), Text: Visible(text, MaxText), cuts: []cut{{start, end, ""}}})
		pos = end
	}
	return out
}

// closeOf finds the matching </name> for an element whose open tag ends at
// from. Without one, the element runs to the next blank line.
func closeOf(lower, name string, from int) (bodyEnd, end int) {
	depth := 1
	open, cls := "<"+name, "</"+name
	for i := from; i < len(lower); {
		o := strings.Index(lower[i:], open)
		c := strings.Index(lower[i:], cls)
		if c < 0 {
			break
		}
		if o >= 0 && o < c {
			depth++
			i += o + len(open)
			continue
		}
		depth--
		if depth == 0 {
			gt := strings.IndexByte(lower[i+c:], '>')
			if gt < 0 {
				return i + c, len(lower)
			}
			return i + c, i + c + gt + 1
		}
		i += c + len(cls)
	}
	if b := strings.Index(lower[from:], "\n\n"); b >= 0 {
		return from + b, from + b
	}
	return len(lower), len(lower)
}

// ---- Text the renderer drops -----------------------------------------------

// Alt text and titles longer than this are reported even when they say
// nothing suspicious. Descriptive alt text is good practice, so its limit is
// generous.
const (
	longAlt   = 200
	longTitle = 100
)

var (
	mdImage   = regexp.MustCompile(`!\[([^\]]+)\]\(`)
	htmlAlt   = regexp.MustCompile(`(?i)<img\b[^<>]*?\salt\s*=\s*"([^"]*)"`)
	mdTitle   = regexp.MustCompile(`\]\(\s*<?[^()\s<>]+>?\s+(?:"([^"]*)"|'([^']*)')\s*\)`)
	htmlTitle = regexp.MustCompile(`(?i)<[a-z][^<>]*?\stitle\s*=\s*"([^"]*)"`)
	linkDef   = regexp.MustCompile(`(?m)^ {0,3}\[([^\]\n^][^\]\n]*)\]:[ \t]*(\S+)(?:[ \t]+(?:"([^"\n]*)"|'([^'\n]*)'|\(([^)\n]*)\)))?[ \t\r]*$`)
)

// detectDropped finds text in places Markdown rendering does not show:
// image alt text, link titles and link definitions nobody refers to.
func detectDropped(d *doc) []Finding {
	if d.kind != Markdown {
		return nil
	}
	var out []Finding
	quoted := func(re *regexp.Regexp, detector, where string, long int) {
		for _, m := range re.FindAllStringSubmatchIndex(d.prose, -1) {
			for g := 2; g+1 < len(m); g += 2 {
				if m[g] < 0 {
					continue
				}
				text := html.UnescapeString(d.raw[m[g]:m[g+1]])
				sev, note := classify(text)
				if utf8.RuneCountInString(text) < long && sev == Info {
					continue
				}
				out = append(out, Finding{Line: d.line(m[g]), Detector: detector, Severity: sev,
					Note: join(where, note), Text: Visible(text, MaxText), cuts: []cut{{m[g], m[g+1], ""}}})
			}
		}
	}
	quoted(mdImage, "alt-text", "image alt text", longAlt)
	quoted(htmlAlt, "alt-text", "image alt text", longAlt)
	quoted(mdTitle, "link-title", "link title, shown only on hover", longTitle)
	quoted(htmlTitle, "link-title", "title attribute, shown only on hover", longTitle)

	lower := asciiLower(d.prose)
	for _, m := range linkDef.FindAllStringSubmatchIndex(d.prose, -1) {
		label := asciiLower(d.raw[m[2]:m[3]])
		dest := d.raw[m[4]:m[5]]
		title := ""
		for g := 6; g+1 < len(m); g += 2 {
			if m[g] >= 0 {
				title = d.raw[m[g]:m[g+1]]
			}
		}
		if strings.TrimSpace(title) == "" {
			continue
		}
		trick := dest == "#" || dest == "<>" || label == "//" || label == "comment"
		if !trick && used(lower, label) {
			continue
		}
		where := "link definition that nothing refers to"
		if trick {
			where = "link definition used as a comment"
		}
		end := m[1]
		if end < len(d.raw) && d.raw[end] == '\n' {
			end++
		}
		sev, note := classify(title)
		out = append(out, Finding{Line: d.line(m[0]), Detector: "link-def", Severity: sev,
			Note: join(where, note), Text: Visible(title, MaxText), cuts: []cut{{m[0], end, ""}}})
	}
	return out
}

// used reports whether [label] appears anywhere except in its definition.
func used(lower, label string) bool {
	ref := "[" + label + "]"
	for i := 0; ; {
		j := strings.Index(lower[i:], ref)
		if j < 0 {
			return false
		}
		i += j + len(ref)
		if i >= len(lower) || lower[i] != ':' {
			return true
		}
	}
}

// ---- Base64 ----------------------------------------------------------------

var b64 = regexp.MustCompile(`[A-Za-z0-9+/]{120,}={0,2}`)

// detectBase64 finds long base64 blobs. A blob that decodes to text is shown
// decoded and ranked like any other hidden text.
func detectBase64(d *doc) []Finding {
	if d.kind == HTML {
		return nil
	}
	var out []Finding
	for _, m := range b64.FindAllStringIndex(d.raw, -1) {
		// Blobs inside a URL or a data: URI are images and badges, not text.
		from := strings.LastIndexAny(d.raw[:m[0]], " \t\n\"'(<") + 1
		if before := asciiLower(d.raw[from:m[0]]); strings.Contains(before, "data:") || strings.Contains(before, "://") {
			continue
		}
		blob := strings.TrimRight(d.raw[m[0]:m[1]], "=")
		if len(blob)%4 == 1 {
			blob = blob[:len(blob)-1]
		}
		data, err := base64.RawStdEncoding.DecodeString(blob)
		if err != nil || len(data) == 0 {
			continue
		}
		f := Finding{Line: d.line(m[0]), Detector: "base64", cuts: []cut{{m[0], m[1], "[base64 removed]"}}}
		if printable(data) {
			sev, note := classify(string(data))
			f.Severity = bump(sev)
			f.Note = join("base64, decoded", note)
			f.Text = Visible(string(data), MaxText)
		} else {
			if len(blob) < 200 || !looksRandom(blob) {
				continue
			}
			f.Note = "base64, binary content"
			f.Text = fmt.Sprintf("%d bytes: %s", len(data), Visible(blob, 40))
		}
		out = append(out, f)
	}
	return out
}

func printable(data []byte) bool {
	if !utf8.Valid(data) {
		return false
	}
	bad := 0
	for _, c := range data {
		if c < 0x20 && c != '\n' && c != '\r' && c != '\t' || c == 0x7F {
			bad++
		}
	}
	return bad*20 <= len(data)
}

// looksRandom separates real base64 from long paths and hex strings.
func looksRandom(s string) bool {
	var upper, lower, digit, slash int
	for _, c := range s {
		switch {
		case c >= 'A' && c <= 'Z':
			upper++
		case c >= 'a' && c <= 'z':
			lower++
		case c >= '0' && c <= '9':
			digit++
		case c == '/':
			slash++
		}
	}
	n := len(s)
	return upper > n/10 && lower > n/10 && digit > n/40 && slash < n/20
}
