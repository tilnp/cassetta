package buildtest

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/tilnp/cassetta/internal/archtest"
)

var (
	mdHeading = regexp.MustCompile(`^#{1,6} +(.*?)[ #]*$`)
	mdLink    = regexp.MustCompile(`\]\(<?([^()\s>]+(?:\([^()\s]*\)[^()\s>]*)*)>?(?: +"[^"]*")?\)`)
	mdText    = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	htmlLink  = regexp.MustCompile(`<[a-z]+[^>]*? (?:href|src|srcset|id|name)="[^"]*"[^>]*>`)
	htmlAttr  = regexp.MustCompile(` (href|src|srcset|id|name)="([^"]*)"`)
	codeSpan  = regexp.MustCompile("`+[^`]*`+")
)

// markdown is what a Markdown file links to and what can be linked to in it.
type markdown struct {
	links   []string // "line: target"
	anchors map[string]bool
}

func parseMarkdown(text string) markdown {
	m := markdown{anchors: map[string]bool{}}
	seen, fence := map[string]int{}, ""
	for i, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimLeft(line, " >")
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			continue
		}
		if h := mdHeading.FindStringSubmatch(line); h != nil {
			slug := headingSlug(h[1])
			if n := seen[slug]; n > 0 {
				m.anchors[fmt.Sprintf("%s-%d", slug, n)] = true
			} else {
				m.anchors[slug] = true
			}
			seen[slug]++
		}
		plain := codeSpan.ReplaceAllString(line, "`code`")
		for _, l := range mdLink.FindAllStringSubmatch(plain, -1) {
			m.links = append(m.links, fmt.Sprintf("%d: %s", i+1, l[1]))
		}
		for _, tag := range htmlLink.FindAllString(plain, -1) {
			for _, a := range htmlAttr.FindAllStringSubmatch(tag, -1) {
				if a[1] == "id" || a[1] == "name" {
					m.anchors[a[2]] = true
				} else {
					m.links = append(m.links, fmt.Sprintf("%d: %s", i+1, a[2]))
				}
			}
		}
	}
	return m
}

// headingSlug is the anchor GitHub gives a heading: its text in lower case without punctuation, spaces as hyphens.
func headingSlug(heading string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		case r == ' ':
			return '-'
		case r == '-' || r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
			return r
		}
		return -1
	}, mdText.ReplaceAllString(heading, "$1"))
}

// brokenLinks lists the relative links of the Markdown files (slash paths under root) that lead nowhere: to a file that
// isn't in files, or to an anchor its Markdown file doesn't have. Links to other sites aren't followed.
func brokenLinks(root string, files []string) ([]string, error) {
	docs, exists := map[string]markdown{}, map[string]bool{}
	for _, f := range files {
		for d := f; d != "."; d = path.Dir(d) { // a directory may be linked to as well
			exists[d] = true
		}
		if !strings.HasSuffix(f, ".md") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f)))
		if errors.Is(err, fs.ErrNotExist) { // deleted, but not staged yet
			delete(exists, f)
			continue
		} else if err != nil {
			return nil, err
		}
		docs[f] = parseMarkdown(string(b))
	}
	var broken []string
	for f, doc := range docs {
		for _, l := range doc.links {
			line, target, _ := strings.Cut(l, ": ")
			u, err := url.Parse(target)
			if err != nil {
				broken = append(broken, fmt.Sprintf("%s:%s: %s: not a URL", f, line, target))
				continue
			}
			if u.IsAbs() || u.Host != "" {
				continue
			}
			to := f
			if u.Path != "" {
				to = path.Join(path.Dir(f), u.Path)
			}
			if !exists[to] {
				broken = append(broken, fmt.Sprintf("%s:%s: %s: no such file in the repository", f, line, target))
				continue
			}
			if d, ok := docs[to]; ok && u.Fragment != "" && !d.anchors[u.Fragment] {
				broken = append(broken, fmt.Sprintf("%s:%s: %s: no such heading", f, line, target))
			}
		}
	}
	slices.Sort(broken)
	return broken, nil
}

// TestDocLinksResolve: every relative link in the repository's Markdown files leads to a file git has (or could have:
// an untracked one it doesn't ignore), and to a heading that is there.
func TestDocLinksResolve(t *testing.T) {
	root := filepath.Join("..", "..")
	files, err := archtest.RepoFiles(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	broken, err := brokenLinks(root, files)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range broken {
		t.Error(b)
	}
}

func TestBrokenLinks(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"README.md": "# Top\n[ok](docs/a.md) [dir](docs) [ok](docs/a.md#two-words--a-code_name) [self](#top)\n" +
			"[web](https://example.org/x#y) [mail](mailto:a@example.org) ![pic](docs/p.png)\n" +
			"[gone](docs/gone.md) [no heading](docs/a.md#three)\n`[code](nowhere.md)`\n" +
			"```bash\n# not a heading\n[code](nowhere.md)\n```\n[fenced](#not-a-heading)\n",
		"docs/a.md": "## Two words: & a `code_name`\n## [Linked](a.md) text\n## Same\n## Same\n" +
			"[1](#same-1) [2](#same-2) [3](#linked-text) [up](../README.md#top \"title\")\n" +
			"<img src=\"p.png\"> <source srcset=\"q.png\"> <a id=\"here\"></a> [4](#here)\n",
		"docs/p.png": "x",
	}
	names := make([]string, 0, len(files))
	for name, body := range files {
		writeIn(t, root, name, []byte(body))
		names = append(names, name)
	}
	got, err := brokenLinks(root, append(names, "docs/deleted.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"README.md:10: #not-a-heading: no such heading",
		"README.md:4: docs/a.md#three: no such heading",
		"README.md:4: docs/gone.md: no such file in the repository",
		"docs/a.md:5: #same-2: no such heading",
		"docs/a.md:6: q.png: no such file in the repository",
	}
	if !slices.Equal(got, want) {
		t.Errorf("broken links:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
