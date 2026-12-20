package extracttext

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

const markdownFenceMin = 3

type markdownState struct {
	passages   []Passage
	block      strings.Builder
	blockStart int
	inFence    bool
	fenceChar  byte
}

func extractMarkdown(reader io.Reader) ([]Passage, error) {
	buffered := bufio.NewReader(reader)
	state := markdownState{passages: make([]Passage, 0)}
	offset := 0

	for {
		line, err := buffered.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("could not read markdown: %w", err)
		}

		if len(line) > 0 {
			if err := state.handleLine(line, offset); err != nil {
				return nil, err
			}

			offset += len(line)
		}

		if errors.Is(err, io.EOF) {
			break
		}
	}

	if err := state.flush(); err != nil {
		return nil, err
	}

	return state.passages, nil
}

func (s *markdownState) handleLine(line string, offset int) error {
	trimmed := strings.TrimSpace(line)

	char, count := markdownFence(trimmed)
	fence := count >= markdownFenceMin

	if s.inFence {
		s.writeLine(line, offset)

		if fence && char == s.fenceChar && trimmed[count:] == "" {
			s.inFence = false
			return s.flush()
		}

		return nil
	}

	if fence {
		if err := s.flush(); err != nil {
			return err
		}

		s.inFence = true
		s.fenceChar = char
		s.writeLine(line, offset)

		return nil
	}

	if trimmed == "" {
		return s.flush()
	}

	s.writeLine(line, offset)

	return nil
}

func (s *markdownState) writeLine(line string, offset int) {
	if s.block.Len() == 0 {
		s.blockStart = offset
	}

	s.block.WriteString(line)
}

func (s *markdownState) flush() error {
	if s.block.Len() == 0 {
		return nil
	}

	block := []byte(s.block.String())
	base := s.blockStart
	s.block.Reset()
	s.blockStart = 0

	blockPassages, err := extractMarkdownBlock(block, base)
	if err != nil {
		return err
	}

	s.passages = append(s.passages, blockPassages...)

	return nil
}

func markdownFence(trimmed string) (byte, int) {
	if len(trimmed) == 0 {
		return 0, 0
	}

	char := trimmed[0]
	if char != '`' && char != '~' {
		return 0, 0
	}

	count := 0
	for count < len(trimmed) && trimmed[count] == char {
		count++
	}

	return char, count
}

func extractMarkdownBlock(data []byte, base int) ([]Passage, error) {
	document := goldmark.DefaultParser().Parse(text.NewReader(data))
	passages := make([]Passage, 0)

	err := ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		switch node := node.(type) {
		case *ast.Image, *ast.HTMLBlock, *ast.RawHTML:
			return ast.WalkSkipChildren, nil
		case *ast.CodeBlock:
			start, end := nodeRange(node, base)
			passages = addPassage(passages, linesText(node.Lines(), data), start, end)

			return ast.WalkSkipChildren, nil
		case *ast.FencedCodeBlock:
			start, end := nodeRange(node, base)
			passages = addPassage(passages, linesText(node.Lines(), data), start, end)

			return ast.WalkSkipChildren, nil
		case *ast.Paragraph, *ast.TextBlock, *ast.Heading:
			start, end := nodeRange(node, base)
			passages = addPassage(passages, inlineText(node, data), start, end)

			return ast.WalkSkipChildren, nil
		}

		return ast.WalkContinue, nil
	})
	if err != nil {
		return nil, fmt.Errorf("could not parse markdown document: %w", err)
	}

	return passages, nil
}

func nodeRange(node ast.Node, base int) (int, int) {
	lines := node.Lines()
	if lines.Len() == 0 {
		return 0, 0
	}

	return base + lines.At(0).Start, base + lines.At(lines.Len()-1).Stop
}

func linesText(lines *text.Segments, source []byte) string {
	var builder strings.Builder

	for index := range lines.Len() {
		segment := lines.At(index)
		builder.Write(segment.Value(source))
	}

	return builder.String()
}

func inlineText(node ast.Node, source []byte) string {
	var builder strings.Builder

	var walk func(ast.Node)

	walk = func(current ast.Node) {
		switch current := current.(type) {
		case *ast.Text:
			builder.Write(current.Value(source))

			if current.SoftLineBreak() || current.HardLineBreak() {
				builder.WriteByte(' ')
			}

			return
		case *ast.String:
			builder.Write(current.Value)
			return
		case *ast.AutoLink:
			builder.Write(current.Label(source))
			return
		case *ast.Image, *ast.RawHTML:
			return
		}

		for child := current.FirstChild(); child != nil; child = child.NextSibling() {
			walk(child)
		}
	}

	walk(node)

	return builder.String()
}
