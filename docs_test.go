package ewdb

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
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
		for _, u := range c.Unknown {
			t.Errorf("%s: unknown %s", p, u)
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

var (
	linkPattern    = regexp.MustCompile(`\]\(([^)\s]+)\)|src="([^"]+)"`)
	schemePattern  = regexp.MustCompile(`^[a-z][a-z0-9+.-]*:`)
	headingPattern = regexp.MustCompile(`^#{1,6}\s+(.*)$`)
	slugDrop       = regexp.MustCompile(`[^a-z0-9 _-]`)
)

func anchors(t *testing.T, path string) map[string]bool {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]bool{}
	fence := false
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "```") {
			fence = !fence
			continue
		}
		if h := headingPattern.FindStringSubmatch(line); h != nil && !fence {
			slug := slugDrop.ReplaceAllString(strings.ToLower(strings.TrimSpace(h[1])), "")
			m[strings.ReplaceAll(slug, " ", "-")] = true
		}
	}
	return m
}

func TestDocsLinks(t *testing.T) {
	for _, p := range docFiles(t) {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		for n, line := range strings.Split(string(b), "\n") {
			for _, m := range linkPattern.FindAllStringSubmatch(line, -1) {
				target := m[1] + m[2]
				if schemePattern.MatchString(target) {
					continue
				}
				file, frag, _ := strings.Cut(target, "#")
				resolved := p
				if file != "" {
					resolved = filepath.Join(filepath.Dir(p), file)
					if _, err := os.Stat(resolved); err != nil {
						t.Errorf("%s:%d: %s does not exist", p, n+1, target)
						continue
					}
				}
				if frag != "" && strings.HasSuffix(resolved, ".md") && !anchors(t, resolved)[frag] {
					t.Errorf("%s:%d: %s has no heading #%s", p, n+1, target, frag)
				}
			}
		}
	}
}
