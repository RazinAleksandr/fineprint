// Command fineprint shows the text in a repository that a person reading the
// rendered page does not see, but an LLM agent reading the raw file does.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"

	"github.com/RazinAleksandr/fineprint/internal/scan"
)

var version = "dev"

const usage = `fineprint shows the text your coding agent reads and you don't.

Usage:
  fineprint [flags] [path ...]     scan files or directories (default ".")
  fineprint [flags] owner/repo     download a GitHub repository and scan it
  fineprint --strip file           print a cleaned copy of one file

Flags:
  --all       scan every text file, not only docs and agent instructions
  --json      print findings as JSON
  --strip     write the file without its hidden text to stdout
  --version   print the version

Exit status: 0 nothing at "high", 1 at least one "high" finding, 2 error.
`

const maxFileSize = 5 << 20

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	var all, asJSON, strip bool
	var targets []string
	for _, a := range args {
		switch a {
		case "--all", "-all":
			all = true
		case "--json", "-json":
			asJSON = true
		case "--strip", "-strip":
			strip = true
		case "--version", "-version":
			fmt.Fprintln(stdout, "fineprint", buildVersion())
			return 0
		case "-h", "--help", "-help":
			fmt.Fprint(stdout, usage)
			return 0
		default:
			if strings.HasPrefix(a, "-") {
				fmt.Fprintf(stderr, "fineprint: unknown flag %s\n\n%s", a, usage)
				return 2
			}
			targets = append(targets, a)
		}
	}
	if strip {
		if len(targets) != 1 {
			fmt.Fprintln(stderr, "fineprint: --strip takes exactly one file")
			return 2
		}
		data, err := os.ReadFile(targets[0])
		if err != nil {
			fmt.Fprintln(stderr, "fineprint:", err)
			return 2
		}
		io.WriteString(stdout, scan.Strip(targets[0], data))
		return 0
	}
	if len(targets) == 0 {
		targets = []string{"."}
	}

	var findings []scan.Finding
	files := 0
	for _, t := range targets {
		root, prefix := t, ""
		if _, err := os.Stat(t); err != nil {
			spec, ok := repoSpec(t)
			if !ok {
				fmt.Fprintln(stderr, "fineprint:", err)
				return 2
			}
			dir, err := fetchRepo(spec, all)
			if dir != "" {
				defer os.RemoveAll(dir)
			}
			if err != nil {
				fmt.Fprintln(stderr, "fineprint:", err)
				return 2
			}
			root, prefix = dir, spec+":"
		}
		n, fs, err := scanPath(root, prefix, all)
		if err != nil {
			fmt.Fprintln(stderr, "fineprint:", err)
			return 2
		}
		files += n
		findings = append(findings, fs...)
	}

	count := map[scan.Severity]int{}
	for _, f := range findings {
		count[f.Severity]++
	}
	if asJSON {
		if findings == nil {
			findings = []scan.Finding{}
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		enc.Encode(struct {
			Files    int            `json:"files_scanned"`
			Findings []scan.Finding `json:"findings"`
		}{files, findings})
	} else {
		for _, f := range findings {
			fmt.Fprintf(stdout, "%s:%d  %s  %s", f.File, f.Line, f.Severity, f.Detector)
			if f.Note != "" {
				fmt.Fprintf(stdout, "  (%s)", f.Note)
			}
			fmt.Fprintf(stdout, "\n    %s\n", f.Text)
		}
		if len(findings) == 0 {
			fmt.Fprintf(stdout, "no hidden text in %s\n", plural(files, "file"))
		} else {
			fmt.Fprintf(stdout, "\n%s in %s: %d high, %d warn, %d info\n",
				plural(len(findings), "finding"), plural(files, "file"), count[scan.High], count[scan.Warn], count[scan.Info])
		}
	}
	if count[scan.High] > 0 {
		return 1
	}
	return 0
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// scanPath scans one file, or every wanted file under a directory. Paths in
// the findings are shown the way the user gave them.
func scanPath(root, prefix string, all bool) (int, []scan.Finding, error) {
	info, err := os.Stat(root)
	if err != nil {
		return 0, nil, err
	}
	if !info.IsDir() {
		data, err := os.ReadFile(root)
		if err != nil {
			return 0, nil, err
		}
		return 1, scan.Scan(root, data), nil
	}
	var out []scan.Finding
	files := 0
	err = filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if e.IsDir() {
			if n := e.Name(); n == ".git" || n == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		// The full path is used so that "fineprint .github" works too.
		if !e.Type().IsRegular() || !wanted(filepath.ToSlash(path), all) {
			return nil
		}
		if fi, err := e.Info(); err != nil || fi.Size() > maxFileSize {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil || isBinary(data) {
			return nil
		}
		shown := prefix + rel
		if prefix == "" && root != "." {
			shown = filepath.Join(root, rel)
		}
		files++
		out = append(out, scan.Scan(shown, data)...)
		return nil
	})
	return files, out, err
}

var (
	docExt   = map[string]bool{".md": true, ".mdx": true, ".markdown": true, ".mdc": true, ".txt": true, ".html": true, ".htm": true}
	docNames = map[string]bool{"readme": true, ".cursorrules": true, ".windsurfrules": true, ".clinerules": true}
)

// wanted reports whether a file is scanned by default: Markdown, text and
// HTML files, agent instruction files, and everything under .github/.
func wanted(rel string, all bool) bool {
	if all {
		return true
	}
	base := strings.ToLower(filepath.Base(rel))
	return docExt[filepath.Ext(base)] || docNames[base] ||
		strings.HasPrefix(rel, ".github/") || strings.Contains(rel, "/.github/")
}

func isBinary(data []byte) bool {
	if len(data) > 8000 {
		data = data[:8000]
	}
	return bytes.IndexByte(data, 0) >= 0
}

var repoRe = regexp.MustCompile(`^(?:https://github\.com/)?([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+?)(?:\.git)?/?$`)

// repoSpec recognises owner/repo and https://github.com/owner/repo.
func repoSpec(s string) (string, bool) {
	m := repoRe.FindStringSubmatch(s)
	if m == nil || strings.Contains(m[1], "..") {
		return "", false
	}
	return m[1], true
}

// buildVersion prefers the release ldflag and falls back to the module
// version recorded by "go install".
func buildVersion() string {
	if version != "dev" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return version
}
