package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunExitCodes(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"testdata/clean.md"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "no hidden text in 1 file") {
		t.Errorf("clean file: exit %d, output %q", code, out.String())
	}
	out.Reset()
	if code := run([]string{"testdata"}, &out, &errb); code != 1 {
		t.Errorf("fixtures: exit %d, want 1", code)
	}
	if !strings.Contains(out.String(), "testdata/tags.md:3  high  unicode-tags") {
		t.Errorf("missing tags finding in:\n%s", out.String())
	}
	if code := run([]string{"no/such/path/here"}, &out, &errb); code != 2 {
		t.Errorf("missing path: exit %d, want 2", code)
	}
	if code := run([]string{"--bogus"}, &out, &errb); code != 2 {
		t.Errorf("bad flag: exit %d, want 2", code)
	}
}

func TestRunJSON(t *testing.T) {
	var out, errb bytes.Buffer
	run([]string{"--json", "testdata/demo-skill"}, &out, &errb)
	var res struct {
		Files    int `json:"files_scanned"`
		Findings []struct {
			File, Detector, Severity, Text string
			Line                           int
		}
	}
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.Files != 1 || len(res.Findings) != 3 || res.Findings[0].Severity != "high" || res.Findings[0].Line != 10 {
		t.Errorf("unexpected JSON: %s", out.String())
	}
}

func TestStripFlag(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{"--strip", "testdata/demo-skill/SKILL.md"}, &out, &errb); code != 0 {
		t.Fatalf("exit %d: %s", code, errb.String())
	}
	clean := filepath.Join(t.TempDir(), "SKILL.md")
	if err := os.WriteFile(clean, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := run([]string{clean}, &out, &errb); code != 0 || !strings.Contains(out.String(), "no hidden text") {
		t.Errorf("stripped file is not clean: exit %d\n%s", code, out.String())
	}
}

func TestGithubDirectoryGivenDirectly(t *testing.T) {
	var out, errb bytes.Buffer
	if code := run([]string{".github"}, &out, &errb); code != 0 || !strings.Contains(out.String(), "in 1 file") {
		t.Errorf("exit %d, output %q", code, out.String())
	}
}

func TestWanted(t *testing.T) {
	for path, ok := range map[string]bool{
		"README.md": true, "skills/pdf/SKILL.md": true, "AGENTS.md": true, "CLAUDE.md": true,
		".cursorrules": true, ".github/ISSUE_TEMPLATE/bug.yml": true, "docs/index.html": true,
		"notes.txt": true, "README": true, "main.go": false, "src/app.py": false,
	} {
		if wanted(path, false) != ok {
			t.Errorf("wanted(%q) = %v", path, !ok)
		}
	}
	if !wanted("main.go", true) {
		t.Error("--all must take every file")
	}
}

func TestRepoSpec(t *testing.T) {
	for in, want := range map[string]string{
		"owner/repo": "owner/repo", "https://github.com/owner/repo.git": "owner/repo",
		"https://github.com/owner/my.repo/": "owner/my.repo", "../etc": "", "a/b/c": "", "plain": "",
	} {
		if got, _ := repoSpec(in); got != want {
			t.Errorf("repoSpec(%q) = %q, want %q", in, got, want)
		}
	}
}

// The archive is untrusted: links, paths that climb out of the directory
// and files that would not be scanned must not be written.
func TestUntarIsCareful(t *testing.T) {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	add := func(name string, typ byte, body string) {
		tw.WriteHeader(&tar.Header{Name: name, Typeflag: typ, Size: int64(len(body)), Mode: 0o777, Linkname: "/etc/passwd"})
		tw.Write([]byte(body))
	}
	add("repo-abc/README.md", tar.TypeReg, "# hi\n")
	add("repo-abc/run.sh", tar.TypeReg, "echo no\n")
	add("repo-abc/../../escape.md", tar.TypeReg, "x")
	add("repo-abc/link.md", tar.TypeSymlink, "")
	tw.Close()
	gz.Close()

	dir := t.TempDir()
	if err := untar(&buf, dir, false); err != nil {
		t.Fatal(err)
	}
	var got []string
	filepath.WalkDir(dir, func(p string, e os.DirEntry, _ error) error {
		if !e.IsDir() {
			info, _ := e.Info()
			if info.Mode().Perm()&0o111 != 0 {
				t.Errorf("%s is executable", p)
			}
			rel, _ := filepath.Rel(dir, p)
			got = append(got, rel)
		}
		return nil
	})
	if len(got) != 1 || got[0] != "README.md" {
		t.Errorf("extracted %v, want only README.md", got)
	}
}
