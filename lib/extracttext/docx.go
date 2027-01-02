package extracttext

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

const (
	docxTempPattern       = "extracttext-docx-*"
	docxTagParagraph      = "p"
	docxTagText           = "t"
	docxTagTab            = "tab"
	docxTagBreak          = "br"
	docxTagCarriageReturn = "cr"
)

func extractDOCX(reader io.Reader) (_ []Passage, err error) {
	temp, err := os.CreateTemp("", docxTempPattern)
	if err != nil {
		return nil, fmt.Errorf("could not create docx temp file: %w", err)
	}

	path := temp.Name()
	defer func() {
		err = errors.Join(err, temp.Close(), os.Remove(path))
	}()

	size, err := io.Copy(temp, reader)
	if err != nil {
		return nil, fmt.Errorf("could not copy docx input: %w", err)
	}

	archive, err := zip.NewReader(temp, size)
	if err != nil {
		return nil, fmt.Errorf("could not open docx archive: %w", err)
	}

	var (
		document *zip.File
		parts    []*zip.File
	)

	for _, file := range archive.File {
		switch {
		case file.Name == docxDocumentPath:
			document = file
		case isDOCXHeaderFooter(file.Name):
			parts = append(parts, file)
		}
	}

	if document == nil {
		return nil, ErrUnsupported
	}

	sort.Slice(parts, func(i, j int) bool {
		return parts[i].Name < parts[j].Name
	})

	passages, err := parseDOCXFile(document)
	if err != nil {
		return nil, err
	}

	for _, file := range parts {
		partPassages, err := parseDOCXFile(file)
		if err != nil {
			return nil, err
		}

		passages = append(passages, partPassages...)
	}

	return passages, nil
}

func isDOCXHeaderFooter(name string) bool {
	if !strings.HasSuffix(name, ".xml") {
		return false
	}

	return strings.HasPrefix(name, "word/header") || strings.HasPrefix(name, "word/footer")
}

func parseDOCXFile(file *zip.File) (_ []Passage, err error) {
	reader, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("could not open docx part %q: %w", file.Name, err)
	}

	defer func() {
		err = errors.Join(err, reader.Close())
	}()

	return parseDOCXDocument(reader)
}

type docxState struct {
	passages       []Passage
	builder        strings.Builder
	paragraphDepth int
	inText         bool
}

func parseDOCXDocument(reader io.Reader) ([]Passage, error) {
	decoder := xml.NewDecoder(reader)
	state := docxState{passages: make([]Passage, 0)}

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, fmt.Errorf("could not parse docx document: %w", err)
		}

		state.handleToken(token)
	}

	return state.passages, nil
}

func (s *docxState) handleToken(token xml.Token) {
	switch token := token.(type) {
	case xml.StartElement:
		switch token.Name.Local {
		case docxTagParagraph:
			if s.paragraphDepth == 0 {
				s.builder.Reset()
			}

			s.paragraphDepth++
		case docxTagText:
			s.inText = true
		case docxTagTab, docxTagBreak, docxTagCarriageReturn:
			if s.paragraphDepth > 0 {
				s.builder.WriteByte(' ')
			}
		}
	case xml.CharData:
		if s.inText {
			s.builder.Write(token)
		}
	case xml.EndElement:
		switch token.Name.Local {
		case docxTagText:
			s.inText = false
		case docxTagParagraph:
			s.paragraphDepth--
			if s.paragraphDepth <= 0 {
				s.paragraphDepth = 0
				s.flush()
			}
		}
	}
}

func (s *docxState) flush() {
	s.passages = addPassage(s.passages, s.builder.String(), 0, 0)
	s.builder.Reset()
}
