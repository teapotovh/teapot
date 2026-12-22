package extracttext

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	defaultPDFToText = "pdftotext"
	pdfMagic         = "%PDF-"
	pdfHeaderLimit   = 1024
	detectionSize    = 1024
	zipMagic         = "PK\x03\x04"
	docxDocumentPath = "word/document.xml"
)

var (
	// ErrUnsupported reports a file format that the library does not support.
	ErrUnsupported = errors.New("unsupported file format")
	// ErrPDFToText reports a pdftotext command failure.
	ErrPDFToText = errors.New("pdftotext failed")
)

// Passage is a text block extracted from a document.
type Passage struct {
	Text string
	// Page is the 1-based page number, or 0 when the format has no pages.
	Page int
	// Rect is the bounding box in PDF points, or zero when it is not known.
	Rect Rect

	source sourceMap
}

// SourceRange maps a byte range in Text to a byte range in the source file.
// It returns false when the passage has no source coordinates.
func (p Passage) SourceRange(start, end int) (int, int, bool) {
	return p.source.rangeOf(start, end)
}

// Rect is a bounding box in PDF points with its origin at the top left.
type Rect struct {
	XMin float64
	YMin float64
	XMax float64
	YMax float64
}

type format uint8

const (
	formatUnknown format = iota
	formatPDF
	formatDOCX
	formatHTML
	formatMarkdown
)

// ExtractText extracts text passages from files.
type ExtractText struct{}

// NewExtractText creates a new text extractor.
func NewExtractText() *ExtractText {
	return &ExtractText{}
}

// Extract reads a file and returns its text passages.
func (e *ExtractText) Extract(reader io.Reader) ([]Passage, error) {
	buffered := bufio.NewReaderSize(reader, detectionSize)

	prefix, err := buffered.Peek(detectionSize)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("could not read input: %w", err)
	}

	switch detectFormat(prefix) {
	case formatPDF:
		return extractPDF(buffered)
	case formatDOCX:
		return extractDOCX(buffered)
	case formatHTML:
		return extractHTML(buffered)
	case formatMarkdown:
		return extractMarkdown(buffered)
	case formatUnknown:
		return nil, ErrUnsupported
	}

	return nil, ErrUnsupported
}

func detectFormat(prefix []byte) format {
	if len(prefix) == 0 {
		return formatUnknown
	}

	if bytes.Contains(prefix[:min(len(prefix), pdfHeaderLimit)], []byte(pdfMagic)) {
		return formatPDF
	}

	if bytes.HasPrefix(prefix, []byte(zipMagic)) {
		return formatDOCX
	}

	contentType := http.DetectContentType(prefix)
	if strings.HasPrefix(contentType, "text/html") {
		return formatHTML
	}

	if strings.HasPrefix(contentType, "text/plain") {
		return formatMarkdown
	}

	return formatUnknown
}

func normalizeText(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func addPassage(passages []Passage, value string) []Passage {
	value = normalizeText(value)
	if value == "" {
		return passages
	}

	return append(passages, Passage{Text: value})
}
