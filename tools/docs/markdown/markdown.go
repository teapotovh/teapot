package markdown

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// ErrMissingFrontMatterFields reports a page without all required fields.
var ErrMissingFrontMatterFields = errors.New("missing required front matter fields")

// ErrNoFrontMatter reports a page without front matter.
var ErrNoFrontMatter = errors.New("could not find front matter")

type ParsedFile struct {
	FrontMatter FrontMatter
	HTML        string
}

type FrontMatter struct {
	Title       string     `json:"title"`
	Description string     `json:"description"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   *time.Time `json:"updatedAt"`
}

func (fm *FrontMatter) validate() error {
	missingFields := []string{}
	if fm.Title == "" {
		missingFields = append(missingFields, "title")
	}

	if fm.CreatedAt.IsZero() {
		missingFields = append(missingFields, "created-at")
	}

	if len(missingFields) > 0 {
		return fmt.Errorf(
			"%w: %s",
			ErrMissingFrontMatterFields,
			strings.Join(missingFields, ", "),
		)
	}

	return nil
}

const indexFile = "index.html"

// URL returns the generated URL for a markdown source path.
func URL(filePath string) string {
	trimmed := strings.TrimSuffix(filePath, ".md")
	if path.Base(filePath) == "index.md" {
		return trimmed + ".html"
	}

	return path.Join(trimmed, indexFile)
}

// Link returns the link target for a markdown source path.
func Link(filePath string) string {
	return "/" + strings.TrimSuffix(URL(filePath), indexFile)
}

type linkTransformer struct {
	source string
}

func (t *linkTransformer) Transform(
	node *ast.Document,
	reader text.Reader,
	pc parser.Context,
) {
	_ = ast.Walk(node, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Kind() != ast.KindLink {
			return ast.WalkContinue, nil
		}

		// The link kind guarantees an *ast.Link node.
		link := n.(*ast.Link)
		dest := string(link.Destination)

		if strings.HasPrefix(dest, "http://") || strings.HasPrefix(dest, "https://") {
			link.SetAttribute([]byte("target"), []byte("_blank"))
			link.SetAttribute([]byte("rel"), []byte("noopener noreferrer"))

			return ast.WalkContinue, nil
		}

		if rewritten, ok := rewriteRelativeLink(t.source, dest); ok {
			link.Destination = []byte(rewritten)
		}

		return ast.WalkContinue, nil
	})
}

func rewriteRelativeLink(source, dest string) (string, bool) {
	target, suffix := splitLinkSuffix(dest)
	if path.IsAbs(target) || strings.Contains(target, ":") || !strings.HasSuffix(target, ".md") {
		return "", false
	}

	resolved := path.Clean(path.Join(path.Dir(source), target))

	return Link(resolved) + suffix, true
}

func splitLinkSuffix(dest string) (string, string) {
	index := strings.IndexAny(dest, "?#")
	if index < 0 {
		return dest, ""
	}

	return dest[:index], dest[index:]
}

func Parse(reader io.Reader, source string) (*ParsedFile, error) {
	pf, err := readPageFile(reader)
	if err != nil {
		return nil, err
	}

	parsedFile := &ParsedFile{}

	if err := json.Unmarshal(pf.frontMatter, &parsedFile.FrontMatter); err != nil {
		return nil, err
	}

	if err := parsedFile.FrontMatter.validate(); err != nil {
		return nil, err
	}

	md := goldmark.New(
		goldmark.WithExtensions(extension.Table),
		goldmark.WithParserOptions(
			parser.WithASTTransformers(
				util.Prioritized(&linkTransformer{source: source}, 100),
			),
		),
	)

	buf := &bytes.Buffer{}
	if err := md.Convert(pf.content, buf); err != nil {
		return nil, err
	}

	parsedFile.HTML = buf.String()

	return parsedFile, nil
}

var frontMatterDelimiter = []byte{'-', '-', '-'}

type rawFile struct {
	frontMatter []byte
	content     []byte
}

func readPageFile(reader io.Reader) (*rawFile, error) {
	frontMatter := make([]byte, 0, 1024)
	content := make([]byte, 0, 1024)

	scanner := bufio.NewScanner(reader)
	scanner.Scan()
	firstLine := scanner.Bytes()

	inFrontMatter := bytes.Equal(firstLine, frontMatterDelimiter)
	if !inFrontMatter {
		return nil, ErrNoFrontMatter
	}

	for scanner.Scan() {
		line := scanner.Bytes()
		if inFrontMatter && bytes.Equal(line, frontMatterDelimiter) {
			inFrontMatter = false

			continue
		}

		if inFrontMatter {
			frontMatter = appendLine(frontMatter, string(line))
		} else {
			content = appendLine(content, string(line))
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return &rawFile{
		frontMatter: frontMatter,
		content:     content,
	}, nil
}

func appendLine(b []byte, line string) []byte {
	b = append(b, line...)
	b = append(b, '\n')

	return b
}
