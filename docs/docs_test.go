package docs_test

import (
	"encoding/xml"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "refresh the checked layers lesson")

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Verify the output before reusing it anywhere else. Updating a guide must
// never silently accept a changed program result.
func checkedOutput(t *testing.T, name string) string {
	t.Helper()
	_, part, ok := strings.Cut(read(t, "../examples/README.md"), "## "+name+"\n")
	if !ok {
		t.Fatalf("missing example %s", name)
	}
	section, _, _ := strings.Cut(part, "\n## ")
	_, tail, ok := strings.Cut(section, "go run ./examples/"+name+"\n```\n\n```")
	if !ok {
		t.Fatalf("missing command or output for %s", name)
	}
	_, tail, _ = strings.Cut(tail, "\n")
	expected, _, ok := strings.Cut(tail, "```")
	if !ok || expected == "" {
		t.Fatalf("missing output for %s", name)
	}
	cmd := exec.Command("go", "run", "./examples/"+name)
	cmd.Dir = ".."
	got, err := cmd.CombinedOutput()
	if err != nil || string(got) != expected {
		t.Fatalf("%s: %v\ngot %s\nwant %s", name, err, got, expected)
	}
	return expected
}

func TestPublishedPrograms(t *testing.T) {
	for _, name := range []string{"attrs", "controlflow", "validation", "redaction"} {
		t.Run(name, func(t *testing.T) { checkedOutput(t, name) })
	}
}

func TestLesson(t *testing.T) {
	output := checkedOutput(t, "layers")
	src := read(t, "../examples/layers/main.go")
	start, end := strings.Index(src, "// findUser "), strings.Index(src, "// run ")
	if start < 0 || end <= start {
		t.Fatal("missing layer functions")
	}
	page := read(t, "learn.md")
	want := page
	for id, block := range map[string]string{
		"layers": "go\n" + strings.TrimSpace(src[start:end]),
		"record": "json\n" + strings.TrimSpace(output),
	} {
		marker := "<!-- " + id + " -->\n"
		before, rest, found := strings.Cut(want, marker)
		_, after, closed := strings.Cut(rest, "<!-- end -->")
		if !found || !closed || strings.Count(want, marker) != 1 {
			t.Fatalf("invalid %s markers", id)
		}
		want = before + marker + "```" + block + "\n```\n<!-- end -->" + after
	}
	if page == want {
		return
	}
	if !*update {
		t.Fatal("stale lesson, run go test ./docs -run TestLesson -update")
	}
	if err := os.WriteFile("learn.md", []byte(want), 0644); err != nil {
		t.Fatal(err)
	}
}

// The project uses relative inline Markdown links and simple heading anchors.
func TestLocalLinks(t *testing.T) {
	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	pages, err := filepath.Glob(filepath.Join(root, "*.md"))
	if err != nil || len(pages) == 0 {
		t.Fatal("no documentation pages")
	}
	link := regexp.MustCompile(`\]\(([^ )]+)\)`)
	heading := regexp.MustCompile(`(?m)^#+ (.+)$`)
	punctuation := regexp.MustCompile("[^a-z0-9 -]")
	seen := map[string]bool{}
	count := 0
	for _, page := range append(pages, filepath.Join(root, "..", "README.md"), filepath.Join(root, "..", "examples", "README.md"), filepath.Join(root, "..", "KNOWN.md"), filepath.Join(root, "..", "CHANGELOG.md")) {
		for _, m := range link.FindAllStringSubmatch(read(t, page), -1) {
			if strings.Contains(m[1], "://") {
				continue
			}
			path, anchor, _ := strings.Cut(m[1], "#")
			if path == "" {
				path = page
			} else {
				path = filepath.Join(filepath.Dir(page), path)
			}
			count++
			seen[path] = true
			if _, err := os.Stat(path); err != nil {
				t.Errorf("%s: %v", page, err)
				continue
			}
			if anchor == "" {
				continue
			}
			found := false
			for _, h := range heading.FindAllStringSubmatch(read(t, path), -1) {
				id := punctuation.ReplaceAllString(strings.ToLower(h[1]), "")
				if strings.ReplaceAll(id, " ", "-") == anchor {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s: unknown anchor %s", page, m[1])
			}
		}
	}
	for _, page := range pages {
		if !seen[page] {
			t.Errorf("unlinked page %s", page)
		}
	}
	t.Logf("%d relative links across %d pages including README", count, len(pages)+4)
	for _, file := range []string{"assets/representations.svg", "assets/consumers.svg"} {
		if !seen[filepath.Join(root, file)] {
			t.Errorf("unlinked diagram %s", file)
		}
		var svg struct {
			XMLName     xml.Name `xml:"svg"`
			Title       string   `xml:"title"`
			Description string   `xml:"desc"`
			ViewBox     string   `xml:"viewBox,attr"`
		}
		if err := xml.Unmarshal([]byte(read(t, file)), &svg); err != nil || svg.Description == "" || svg.Title == "" || svg.ViewBox == "" {
			t.Errorf("invalid diagram %s: %v", file, err)
		}
	}
}
