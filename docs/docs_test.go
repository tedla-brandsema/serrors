package docs_test

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "refresh verified documentation examples")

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

// Indent complete JSON records for the guide. Keep non-JSON lines, including
// the simulated tracing span and the response prefix, exactly as printed.
func readableRecords(t *testing.T, output string) string {
	t.Helper()
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var buf bytes.Buffer
		if err := json.Indent(&buf, []byte(line), "", "  "); err != nil {
			t.Fatal(err)
		}
		lines[i] = buf.String()
	}
	return strings.Join(lines, "\n")
}

func program(t *testing.T, name string) string {
	t.Helper()
	return "go\n" + strings.TrimSpace(read(t, "../examples/"+name+"/main.go"))
}

func TestLesson(t *testing.T) {
	row := checkedOutput(t, "importrow")
	src := read(t, "../examples/importrow/main.go")
	start, end := strings.Index(src, "var errMissingCode "), strings.Index(src, "func main()")
	if start < 0 || end <= start {
		t.Fatal("missing row check")
	}
	refresh(t, "../README.md", map[string]string{
		"check-row":     "go\n" + strings.TrimSpace(src[start:end]),
		"import-result": "text\n" + strings.TrimSpace(row),
	})
	refresh(t, "learn.md", map[string]string{
		"importrow":        program(t, "importrow"),
		"importrow-output": "text\n" + strings.TrimSpace(row),
	})

	const base = "https://raw.githubusercontent.com/tedla-brandsema/serrors/dcb1a5e6f16827bf44ef9c53df34b6299c02324a/examples/"
	page := read(t, "cookbook.md")
	blocks := map[string]string{}
	for _, recipe := range []struct{ heading, name string }{
		{"Keep context across packages", "layers"},
		{"Decide whether to retry", "controlflow"},
		{"Report independent failures", "validation"},
		{"Name two failures in one record", "recovery"},
		{"Redact a field in a log", "redaction"},
		{"Limit a public response", "attrs"},
	} {
		name := recipe.name
		_, rest, found := strings.Cut(page, "\n## "+recipe.heading+"\n")
		body, _, _ := strings.Cut(rest, "\n## ")
		if !found || !strings.Contains(body, "<!-- "+name+"-output -->") {
			t.Fatalf("missing recipe or misplaced output for %s", name)
		}
		if name == "recovery" {
			if !strings.Contains(body, "<!-- recovery -->") {
				t.Fatal("missing recovery program")
			}
			blocks[name] = program(t, name)
		} else if strings.Count(body, "[main.go]("+base+name+"/main.go)") != 1 {
			t.Fatalf("expected the pinned %s program link in its recipe", name)
		}
		output := checkedOutput(t, name)
		blocks[name+"-output"] = "text\n" + readableRecords(t, output)
	}
	refresh(t, "cookbook.md", blocks)
}

func refresh(t *testing.T, path string, blocks map[string]string) {
	t.Helper()
	page := read(t, path)
	want := page
	if path == "cookbook.md" {
		want = numberRecipes(t, page)
	}
	if strings.Count(page, "<!-- end -->") != len(blocks) {
		t.Fatalf("%s: wrong number of example blocks", path)
	}
	for id, block := range blocks {
		marker := "<!-- " + id + " -->\n"
		before, rest, found := strings.Cut(want, marker)
		old, after, closed := strings.Cut(rest, "<!-- end -->")
		if !found || !closed || strings.Count(want, marker) != 1 || strings.Contains(old, "<!-- ") {
			t.Fatalf("invalid %s markers", id)
		}
		want = before + marker + "```" + block + "\n```\n<!-- end -->" + after
	}
	if page == want {
		return
	}
	if !*update {
		t.Fatalf("%s is stale, run go test ./docs -run TestLesson -update", path)
	}
	if err := os.WriteFile(path, []byte(want), 0644); err != nil {
		t.Fatal(err)
	}
}

func numberRecipes(t *testing.T, src string) string {
	t.Helper()
	intro, rest, ok := strings.Cut(src, "<!-- recipes -->")
	_, rest, end := strings.Cut(rest, "<!-- /recipes -->")
	if !ok || !end {
		t.Fatal("missing cookbook contents marker")
	}
	number := regexp.MustCompile("(?m)^---\n\n[*][*]Example [0-9]+ of [0-9]+[*][*]\n\n")
	rest = number.ReplaceAllString(rest, "")
	recipes := strings.Split(rest, "\n## ")
	if len(recipes) < 2 || strings.TrimSpace(recipes[0]) != "" {
		t.Fatal("expected recipe headings")
	}
	recipes = recipes[1:]
	var out strings.Builder
	out.WriteString(intro + "<!-- recipes -->\n## Find an example\n\n")
	for i, recipe := range recipes {
		title, _, _ := strings.Cut(recipe, "\n")
		fmt.Fprintf(&out, "%d. [%s](#%s)\n", i+1, title, headingID(title))
	}
	out.WriteString("<!-- /recipes -->")
	for i, recipe := range recipes {
		fmt.Fprintf(&out, "\n\n---\n\n**Example %d of %d**\n\n## %s", i+1, len(recipes), strings.TrimSpace(recipe))
	}
	return out.String() + "\n"
}

func headingID(title string) string {
	return strings.ReplaceAll(regexp.MustCompile("[^a-z0-9 -]").ReplaceAllString(strings.ToLower(title), ""), " ", "-")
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
				if headingID(h[1]) == anchor {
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
	for _, file := range []string{"assets/representations.svg", "assets/consumers.svg", "assets/wrapping.svg"} {
		if !seen[filepath.Join(root, file)] {
			t.Errorf("unlinked diagram %s", file)
		}
		var svg struct {
			XMLName     xml.Name `xml:"svg"`
			Title       string   `xml:"title"`
			Description string   `xml:"desc"`
			ViewBox     string   `xml:"viewBox,attr"`
			Role        string   `xml:"role,attr"`
			LabelledBy  string   `xml:"aria-labelledby,attr"`
		}
		if err := xml.Unmarshal([]byte(read(t, file)), &svg); err != nil || svg.Description == "" || svg.Title == "" || svg.ViewBox == "" ||
			svg.Role != "img" || svg.LabelledBy != "title description" {
			t.Errorf("invalid diagram %s: %v", file, err)
		}
	}
}
