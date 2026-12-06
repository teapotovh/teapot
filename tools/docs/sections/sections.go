package sections

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/teapotovh/teapot/tools/docs/markdown"
)

type Section struct {
	Pages Pages
	Files []File
}

type Pages []Page

type Page struct {
	URL         string
	Source      string
	Title       string
	Description string
	CreatedAt   time.Time
	UpdatedAt   *time.Time
	Content     string
}

type File struct {
	URL string
}

const ignoredFileName = "AGENTS.md"

type ParseFunc func(io.Reader, string) (*markdown.ParsedFile, error)

func FromFS(contentFS fs.FS, parse ParseFunc) (map[string]*Section, error) {
	sections := make(map[string]*Section)

	err := fs.WalkDir(contentFS, ".", func(filePath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() {
			return nil
		}

		if entry.Name() == ignoredFileName {
			return nil
		}

		dir := filepath.Dir(filePath)
		if _, ok := sections[dir]; !ok {
			sections[dir] = &Section{}
		}

		if !strings.HasSuffix(filePath, ".md") {
			sections[dir].Files = append(sections[dir].Files, File{
				URL: filePath,
			})

			return nil
		}

		file, err := contentFS.Open(filePath)
		if err != nil {
			return err
		}

		parsed, parseErr := parse(file, filePath)

		closeErr := file.Close()
		if parseErr != nil || closeErr != nil {
			return errors.Join(parseErr, closeErr)
		}

		sections[dir].Pages = append(sections[dir].Pages, Page{
			URL:         markdown.URL(filePath),
			Source:      filePath,
			Title:       parsed.FrontMatter.Title,
			Description: parsed.FrontMatter.Description,
			CreatedAt:   parsed.FrontMatter.CreatedAt,
			UpdatedAt:   parsed.FrontMatter.UpdatedAt,
			Content:     parsed.HTML,
		})

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("could not parse content: %w", err)
	}

	return sections, nil
}
