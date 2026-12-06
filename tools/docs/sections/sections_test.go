package sections_test

import (
	"io"
	"io/fs"
	"reflect"
	"sort"
	"testing"
	"testing/fstest"

	"github.com/teapotovh/teapot/tools/docs/markdown"
	"github.com/teapotovh/teapot/tools/docs/sections"
)

func fakeParseFunc(reader io.Reader, _ string) (*markdown.ParsedFile, error) {
	content, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}

	uglyURL := string(content) == "uglyURL"

	return &markdown.ParsedFile{
		FrontMatter: markdown.FrontMatter{
			UglyURL: uglyURL,
		},
	}, nil
}

func TestFromFS(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		contentFS fs.FS
		expected  map[string]*sections.Section
	}{
		{
			name: "can convert a filesystem to sections",
			contentFS: fstest.MapFS{
				"index.md":       &fstest.MapFile{},
				"about.md":       &fstest.MapFile{},
				"AGENTS.md":      &fstest.MapFile{},
				"blog/AGENTS.md": &fstest.MapFile{},
				"blog/index.md":  &fstest.MapFile{},
				"blog/post1.md":  &fstest.MapFile{},
				"blog/post2.md":  &fstest.MapFile{},
			},
			expected: map[string]*sections.Section{
				"blog": {
					Pages: []sections.Page{
						{
							URL:    "blog/index.html",
							Source: "blog/index.md",
						},
						{
							URL:    "blog/post1/index.html",
							Source: "blog/post1.md",
						},
						{
							URL:    "blog/post2/index.html",
							Source: "blog/post2.md",
						},
					},
				},
				".": {
					Pages: []sections.Page{
						{
							URL:    "index.html",
							Source: "index.md",
						},
						{
							URL:    "about/index.html",
							Source: "about.md",
						},
					},
				},
			},
		},
		{
			name: "can ignore non-markdown files when converting",
			contentFS: fstest.MapFS{
				"index.md":   &fstest.MapFile{},
				"about.html": &fstest.MapFile{},
			},
			expected: map[string]*sections.Section{
				".": {
					Pages: []sections.Page{
						{
							URL:    "index.html",
							Source: "index.md",
						},
					},
					Files: []sections.File{
						{
							URL: "about.html",
						},
					},
				},
			},
		},
		{
			name: "can handle uglyURL frontmatter",
			contentFS: fstest.MapFS{
				"post.md": &fstest.MapFile{Data: []byte("uglyURL")},
			},
			expected: map[string]*sections.Section{
				".": {
					Pages: []sections.Page{
						{
							URL:     "post.html",
							Source:  "post.md",
							UglyURL: true,
						},
					},
				},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			actual, err := sections.FromFS(test.contentFS, fakeParseFunc)
			if err != nil {
				t.Fatal(err)
			}

			if len(actual) != len(test.expected) {
				t.Fatalf("expected %d sections, got %d", len(test.expected), len(actual))
			}

			for key, expectedSection := range test.expected {
				actualSection, ok := actual[key]
				if !ok {
					t.Fatalf("expected section %q not found", key)
				}

				sortPages(actualSection.Pages)
				sortPages(expectedSection.Pages)
				sortFiles(actualSection.Files)
				sortFiles(expectedSection.Files)

				if !reflect.DeepEqual(actualSection, expectedSection) {
					t.Fatalf(
						"section %q mismatch: got %v, want %v",
						key,
						actualSection,
						expectedSection,
					)
				}
			}
		})
	}
}

func sortPages(pages []sections.Page) {
	sort.Slice(pages, func(i, j int) bool {
		return pages[i].URL < pages[j].URL
	})
}

func sortFiles(files []sections.File) {
	sort.Slice(files, func(i, j int) bool {
		return files[i].URL < files[j].URL
	})
}
