package ewdb

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ewdb/internal/config"
	"ewdb/internal/tools/input"
)

func TestExampleConfigs(t *testing.T) {
	paths, err := filepath.Glob("docs/examples/*/ewdbd.conf")
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no example configs under docs/examples")
	}
	for _, p := range paths {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		c, err := config.ParseStatic(f)
		f.Close()
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		for _, w := range c.Warnings {
			t.Errorf("%s: %s", p, w)
		}
		for _, w := range input.CheckKeys(c.Section("keys")) {
			t.Errorf("%s: %s", p, w)
		}
	}
}

func docFiles(t *testing.T) []string {
	t.Helper()
	files := []string{"README.md"}
	if _, err := os.Stat("AGENTS.md"); err == nil {
		files = append(files, "AGENTS.md")
	}
	err := filepath.WalkDir("docs", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p == filepath.Join("docs", "superpowers") {
			return filepath.SkipDir
		}
		if !d.IsDir() && strings.HasSuffix(p, ".md") {
			files = append(files, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func forbiddenRune(r rune) bool {
	return r == '\u2014' || (r >= 0x1F300 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF)
}

func TestDocsWritingRules(t *testing.T) {
	for _, p := range docFiles(t) {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		sc := bufio.NewScanner(f)
		for n := 1; sc.Scan(); n++ {
			for _, r := range sc.Text() {
				if forbiddenRune(r) {
					t.Errorf("%s:%d: %q is not allowed in docs", p, n, r)
				}
			}
		}
		f.Close()
	}
}
