package main

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxRepoBytes = 200 << 20
	maxRepoFiles = 20000
)

// fetchRepo downloads the default branch of a public GitHub repository as a
// tarball and unpacks the files that would be scanned into a temporary
// directory. Nothing from the archive is executed: only regular files are
// written, without the executable bit, and links are skipped.
func fetchRepo(spec string, all bool) (string, error) {
	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Get("https://codeload.github.com/" + spec + "/tar.gz/HEAD")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("cannot download %s: %s", spec, resp.Status)
	}
	dir, err := os.MkdirTemp("", "fineprint-")
	if err != nil {
		return "", err
	}
	return dir, untar(resp.Body, dir, all)
}

func untar(r io.Reader, dir string, all bool) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	var total int64
	files := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg || h.Size > maxFileSize {
			continue
		}
		// Names look like "repo-<sha>/path/to/file"; drop the first part.
		_, rel, ok := strings.Cut(path.Clean("/" + h.Name)[1:], "/")
		if !ok || rel == "" || !wanted(rel, all) {
			continue
		}
		dst := filepath.Join(dir, filepath.FromSlash(rel))
		if !strings.HasPrefix(dst, dir+string(filepath.Separator)) {
			continue
		}
		total += h.Size
		files++
		if total > maxRepoBytes || files > maxRepoFiles {
			return fmt.Errorf("repository is too large to scan this way; clone it and run fineprint on the directory")
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, io.LimitReader(tr, maxFileSize))
		f.Close()
		if err != nil {
			return err
		}
	}
}
