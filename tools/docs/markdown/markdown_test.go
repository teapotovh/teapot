package markdown_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/teapotovh/teapot/tools/docs/markdown"
)

const testTitle = "Test Title"

func pageContent(t *testing.T, frontMatter map[string]any, body string) string {
	t.Helper()

	raw, err := json.Marshal(frontMatter)
	if err != nil {
		t.Fatal(err)
	}

	return "---\n" + string(raw) + "\n---\n" + body
}

func validFrontMatter() map[string]any {
	return map[string]any{
		"title":     testTitle,
		"createdAt": "2025-05-13T00:00:00Z",
	}
}

func TestURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		path     string
		expected string
	}{
		{
			name:     "root index",
			path:     "index.md",
			expected: "index.html",
		},
		{
			name:     "root page",
			path:     "about.md",
			expected: "about/index.html",
		},
		{
			name:     "nested index",
			path:     "guide/index.md",
			expected: "guide/index.html",
		},
		{
			name:     "nested page",
			path:     "guide/page.md",
			expected: "guide/page/index.html",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			actual := markdown.URL(test.path)
			if actual != test.expected {
				t.Fatalf("expected URL %q, got %q", test.expected, actual)
			}
		})
	}
}

func TestLink(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		path     string
		expected string
	}{
		{
			name:     "root index",
			path:     "index.md",
			expected: "/",
		},
		{
			name:     "root page",
			path:     "about.md",
			expected: "/about/",
		},
		{
			name:     "nested index",
			path:     "guide/index.md",
			expected: "/guide/",
		},
		{
			name:     "nested page",
			path:     "guide/page.md",
			expected: "/guide/page/",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			actual := markdown.Link(test.path)
			if actual != test.expected {
				t.Fatalf("expected link %q, got %q", test.expected, actual)
			}
		})
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		markdown  string
		source    string
		wantPage  *markdown.ParsedFile
		wantError bool
	}{
		{
			name: "can load a valid page with minimal front matter",
			markdown: pageContent(
				t,
				validFrontMatter(),
				"# Test Content",
			),
			wantPage: &markdown.ParsedFile{
				FrontMatter: markdown.FrontMatter{
					Title:     testTitle,
					CreatedAt: time.Date(2025, 5, 13, 0, 0, 0, 0, time.UTC),
					UpdatedAt: nil,
				},
				HTML: "<h1>Test Content</h1>\n",
			},
		},
		{
			name: "can load a page with all front matter",
			markdown: pageContent(
				t,
				map[string]any{
					"title":       testTitle,
					"description": "Test description",
					"createdAt":   "2025-05-13T00:00:00Z",
					"updatedAt":   "2025-05-14T00:00:00Z",
				},
				"# Test Content",
			),
			wantPage: &markdown.ParsedFile{
				FrontMatter: markdown.FrontMatter{
					Title:       testTitle,
					Description: "Test description",
					CreatedAt:   time.Date(2025, 5, 13, 0, 0, 0, 0, time.UTC),
					UpdatedAt:   new(time.Date(2025, 5, 14, 0, 0, 0, 0, time.UTC)),
				},
				HTML: "<h1>Test Content</h1>\n",
			},
		},
		{
			name:      "can't load a page with no front matter",
			markdown:  "# Test Content",
			wantError: true,
		},
		{
			name:      "can't load a page with empty front matter",
			markdown:  "---\n---\n# Test Content",
			wantError: true,
		},
		{
			name:      "can't load a page with invalid front matter",
			markdown:  "---\n{invalid}\n---\n# Test Content",
			wantError: true,
		},
		{
			name:      "can't load a page with wrong opening front matter delimiter",
			markdown:  "----\n{}\n---\n# Test Content",
			wantError: true,
		},
		{
			name:      "can't load a page with wrong closing front matter delimiter",
			markdown:  "---\n{}\n----\n# Test Content",
			wantError: true,
		},
		{
			name: "can't load a page with missing title in front matter",
			markdown: pageContent(
				t,
				map[string]any{
					"createdAt": "2025-05-13T00:00:00Z",
				},
				"# Test Content",
			),
			wantError: true,
		},
		{
			name: "can't load a page with missing createdAt in front matter",
			markdown: pageContent(
				t,
				map[string]any{
					"title": testTitle,
				},
				"# Test Content",
			),
			wantError: true,
		},
		{
			name: "external HTTP link gets target=_blank",
			markdown: pageContent(
				t,
				validFrontMatter(),
				"[Example](http://example.com)",
			),
			wantPage: &markdown.ParsedFile{
				FrontMatter: markdown.FrontMatter{
					Title:     testTitle,
					CreatedAt: time.Date(2025, 5, 13, 0, 0, 0, 0, time.UTC),
				},
				HTML: `<p><a href="http://example.com" target="_blank" rel="noopener noreferrer">Example</a></p>` + "\n",
			},
		},
		{
			name: "external HTTPS link gets target=_blank",
			markdown: pageContent(
				t,
				validFrontMatter(),
				"[Example](https://example.com)",
			),
			wantPage: &markdown.ParsedFile{
				FrontMatter: markdown.FrontMatter{
					Title:     testTitle,
					CreatedAt: time.Date(2025, 5, 13, 0, 0, 0, 0, time.UTC),
				},
				HTML: `<p><a href="https://example.com" target="_blank" rel="noopener noreferrer">Example</a></p>` + "\n",
			},
		},
		{
			name: "internal anchor link remains unchanged",
			markdown: pageContent(
				t,
				validFrontMatter(),
				"[section](#heading)",
			),
			wantPage: &markdown.ParsedFile{
				FrontMatter: markdown.FrontMatter{
					Title:     testTitle,
					CreatedAt: time.Date(2025, 5, 13, 0, 0, 0, 0, time.UTC),
				},
				HTML: `<p><a href="#heading">section</a></p>` + "\n",
			},
		},
		{
			name: "relative markdown link is rewritten",
			markdown: pageContent(
				t,
				validFrontMatter(),
				"[Other](other.md)",
			),
			source: "guide/page.md",
			wantPage: &markdown.ParsedFile{
				FrontMatter: markdown.FrontMatter{
					Title:     testTitle,
					CreatedAt: time.Date(2025, 5, 13, 0, 0, 0, 0, time.UTC),
				},
				HTML: `<p><a href="/guide/other/">Other</a></p>` + "\n",
			},
		},
		{
			name: "relative parent markdown link is rewritten",
			markdown: pageContent(
				t,
				validFrontMatter(),
				"[Home](../index.md)",
			),
			source: "guide/page.md",
			wantPage: &markdown.ParsedFile{
				FrontMatter: markdown.FrontMatter{
					Title:     testTitle,
					CreatedAt: time.Date(2025, 5, 13, 0, 0, 0, 0, time.UTC),
				},
				HTML: `<p><a href="/">Home</a></p>` + "\n",
			},
		},
		{
			name: "relative markdown link keeps anchor",
			markdown: pageContent(
				t,
				validFrontMatter(),
				"[Part](other.md#part)",
			),
			source: "guide/page.md",
			wantPage: &markdown.ParsedFile{
				FrontMatter: markdown.FrontMatter{
					Title:     testTitle,
					CreatedAt: time.Date(2025, 5, 13, 0, 0, 0, 0, time.UTC),
				},
				HTML: `<p><a href="/guide/other/#part">Part</a></p>` + "\n",
			},
		},
		{
			name: "absolute markdown link remains unchanged",
			markdown: pageContent(
				t,
				validFrontMatter(),
				"[Other](/other.md)",
			),
			source: "guide/page.md",
			wantPage: &markdown.ParsedFile{
				FrontMatter: markdown.FrontMatter{
					Title:     testTitle,
					CreatedAt: time.Date(2025, 5, 13, 0, 0, 0, 0, time.UTC),
				},
				HTML: `<p><a href="/other.md">Other</a></p>` + "\n",
			},
		},
		{
			name: "relative non markdown link remains unchanged",
			markdown: pageContent(
				t,
				validFrontMatter(),
				"[File](other.txt)",
			),
			source: "guide/page.md",
			wantPage: &markdown.ParsedFile{
				FrontMatter: markdown.FrontMatter{
					Title:     testTitle,
					CreatedAt: time.Date(2025, 5, 13, 0, 0, 0, 0, time.UTC),
				},
				HTML: `<p><a href="other.txt">File</a></p>` + "\n",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			page, err := markdown.Parse(strings.NewReader(test.markdown), test.source)
			if err != nil {
				if !test.wantError {
					t.Fatalf("unexpected error: %v", err)
				}

				return
			}

			if test.wantError {
				t.Fatalf("expected error, got nil")
			}

			if !reflect.DeepEqual(page, test.wantPage) {
				t.Fatalf("got page: %v, want page: %v", page, test.wantPage)
			}
		})
	}
}

func TestParseTable(t *testing.T) {
	t.Parallel()

	page, err := markdown.Parse(strings.NewReader(pageContent(
		t,
		validFrontMatter(),
		"| Name | Value |\n| --- | --- |\n| One | Two |",
	)), "index.md")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	for _, expected := range []string{"<table>", "<th>Name</th>", "<td>One</td>"} {
		if !strings.Contains(page.HTML, expected) {
			t.Fatalf("expected %q in page HTML, got %q", expected, page.HTML)
		}
	}
}
