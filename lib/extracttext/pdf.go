package extracttext

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

type pdfBlock struct {
	XMin  float64   `xml:"xMin,attr"`
	YMin  float64   `xml:"yMin,attr"`
	XMax  float64   `xml:"xMax,attr"`
	YMax  float64   `xml:"yMax,attr"`
	Lines []pdfLine `xml:"line"`
}

type pdfLine struct {
	Words []pdfWord `xml:"word"`
}

type pdfWord struct {
	Text string `xml:",chardata"`
}

func extractPDF(reader io.Reader) ([]Passage, error) {
	cmd := exec.Command(defaultPDFToText, "-bbox-layout", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = reader

	var stderr bytes.Buffer

	cmd.Stderr = &stderr

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("could not create pdftotext output pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrPDFToText, err)
	}

	passages, parseErr := parsePDFText(stdout)

	var drainErr error

	if parseErr != nil {
		_, drainErr = io.Copy(io.Discard, stdout)
	}

	waitErr := cmd.Wait()
	if parseErr != nil {
		return nil, errors.Join(parseErr, drainErr, waitErr)
	}

	if waitErr != nil {
		return nil, fmt.Errorf("%w: %w: %s", ErrPDFToText, waitErr, strings.TrimSpace(stderr.String()))
	}

	return passages, nil
}

func parsePDFText(reader io.Reader) ([]Passage, error) {
	decoder := xml.NewDecoder(reader)
	passages := make([]Passage, 0)
	page := 0

	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			return nil, fmt.Errorf("could not parse pdftotext output: %w", err)
		}

		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}

		switch start.Name.Local {
		case "page":
			page++
		case "block":
			var block pdfBlock
			if err := decoder.DecodeElement(&block, &start); err != nil {
				return nil, fmt.Errorf("could not parse pdftotext output: %w", err)
			}

			value := pdfBlockText(block)
			if value == "" {
				continue
			}

			passages = append(passages, Passage{
				Text: value,
				Page: page,
				Rect: Rect{
					XMin: block.XMin,
					YMin: block.YMin,
					XMax: block.XMax,
					YMax: block.YMax,
				},
			})
		}
	}

	return passages, nil
}

func pdfBlockText(block pdfBlock) string {
	lines := make([]string, 0, len(block.Lines))
	for _, line := range block.Lines {
		words := make([]string, 0, len(line.Words))
		for _, word := range line.Words {
			words = append(words, word.Text)
		}

		lines = append(lines, strings.Join(words, " "))
	}

	return normalizeText(strings.Join(lines, " "))
}
