package extracttext

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "embed"
)

//go:embed testdata/pdftotext.html
var pdftotextOutput string

func TestParsePDFTextRealOutput(t *testing.T) {
	t.Parallel()

	passages, err := parsePDFText(strings.NewReader(pdftotextOutput))
	require.NoError(t, err)
	assert.Equal(t, []Passage{
		{
			Text: "Time [s]",
			Page: 1,
			Rect: Rect{XMin: 7.2, YMin: 18.379044, XMax: 65.533226, YMax: 36.293864},
		},
		{
			Text: "Increasing Channels AMD Ryzen 7 PRO 7840U, gcc v12.2.0",
			Page: 1,
			Rect: Rect{XMin: 124.045219, YMin: 6.369755, XMax: 379.913617, YMax: 36.687673},
		},
		{
			Text: "5",
			Page: 1,
			Rect: Rect{XMin: 15.59298, YMin: 74.49485, XMax: 23.806181, YMax: 92.40967},
		},
		{
			Text: "NHWC",
			Page: 1,
			Rect: Rect{XMin: 394.926357, YMin: 85.904508, XMax: 432.630581, YMax: 97.871631},
		},
		{
			Text: "4",
			Page: 1,
			Rect: Rect{XMin: 15.59298, YMin: 154.282551, XMax: 23.806181, YMax: 172.197371},
		},
		{
			Text: "3",
			Page: 1,
			Rect: Rect{XMin: 15.59298, YMin: 234.070252, XMax: 23.806181, YMax: 251.985071},
		},
		{
			Text: "2",
			Page: 1,
			Rect: Rect{XMin: 15.59298, YMin: 313.857953, XMax: 23.806181, YMax: 331.772772},
		},
		{
			Text: "1",
			Page: 1,
			Rect: Rect{XMin: 15.59298, YMin: 393.645653, XMax: 23.806181, YMax: 411.560473},
		},
		{
			Text: "Merged AVX2",
			Page: 1,
			Rect: Rect{XMin: 394.926357, YMin: 399.437307, XMax: 435.79705, YMax: 417.959599},
		},
		{
			Text: "AVX512 Merged+Blocked",
			Page: 1,
			Rect: Rect{XMin: 384.926357, YMin: 456.282871, XMax: 472.136932, YMax: 473.229836},
		},
		{
			Text: "0",
			Page: 1,
			Rect: Rect{XMin: 15.59298, YMin: 473.433354, XMax: 23.806181, YMax: 491.348173},
		},
		{
			Text: "Tensor macro",
			Page: 1,
			Rect: Rect{XMin: 274.926357, YMin: 474.20989, XMax: 344.180125, YMax: 486.177013},
		},
		{
			Text: "32",
			Page: 1,
			Rect: Rect{XMin: 40.882633, YMin: 502.252553, XMax: 57.309034, YMax: 520.167372},
		},
		{
			Text: "64",
			Page: 1,
			Rect: Rect{XMin: 142.337473, YMin: 502.252553, XMax: 158.763874, YMax: 520.167372},
		},
		{
			Text: "128 Input size [MiB]",
			Page: 1,
			Rect: Rect{XMin: 193.797221, YMin: 502.252553, XMax: 310.105018, YMax: 541.088856},
		},
		{
			Text: "256",
			Page: 1,
			Rect: Rect{XMin: 341.13501, YMin: 502.252553, XMax: 365.774611, YMax: 520.167372},
		},
		{
			Text: "512",
			Page: 1,
			Rect: Rect{XMin: 442.58985, YMin: 502.252553, XMax: 467.229451, YMax: 520.167372},
		},
	}, passages)
}

func TestParsePDFTextError(t *testing.T) {
	t.Parallel()

	passages, err := parsePDFText(strings.NewReader("<doc><broken"))
	require.Error(t, err)
	assert.Nil(t, passages)
}

func TestExtractPDFCommand(t *testing.T) {
	dir := t.TempDir()
	samplePath := filepath.Join(dir, "sample.html")
	require.NoError(t, os.WriteFile(samplePath, []byte(pdftotextOutput), 0o600))

	scriptPath := filepath.Join(dir, defaultPDFToText)
	script := fmt.Sprintf("#!/bin/sh\ncat >/dev/null\ncat %s\n", strconv.Quote(samplePath))
	require.NoError(t, os.WriteFile(scriptPath, []byte(script), 0o700)) //nolint:gosec
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	passages, err := NewExtractText().Extract(strings.NewReader("%PDF-1.7\n"))
	require.NoError(t, err)
	assert.Len(t, passages, 17)
	assert.Equal(t, "Time [s]", passages[0].Text)
}

func TestExtractPDFCommandError(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	passages, err := NewExtractText().Extract(bytes.NewBufferString("%PDF-1.7\n"))
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrPDFToText)
	assert.Nil(t, passages)
}
