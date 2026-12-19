package extracttext

import (
	"archive/zip"
	"bytes"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const docxDocument = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:body>
<w:p><w:r><w:delText>Ignored</w:delText><w:t>First</w:t></w:r><w:r><w:t> paragraph</w:t></w:r></w:p>
<w:p><w:r><w:t>Second</w:t><w:tab/><w:t>paragraph</w:t></w:r></w:p>
<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>List item</w:t></w:r></w:p>
<w:tbl><w:tr><w:tc><w:p><w:r><w:t>Cell</w:t></w:r></w:p></w:tc></w:tr></w:tbl>
</w:body>
</w:document>`

const docxHeader = `<?xml version="1.0" encoding="UTF-8"?>
<w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:p><w:r><w:t>Header</w:t></w:r></w:p>
</w:hdr>`

const docxFooter = `<?xml version="1.0" encoding="UTF-8"?>
<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:p><w:r><w:t>Footer</w:t></w:r></w:p>
</w:ftr>`

func TestExtractDOCX(t *testing.T) {
	t.Parallel()

	data := newZip(t, map[string]string{
		docxDocumentPath:   docxDocument,
		"word/header1.xml": docxHeader,
		"word/footer1.xml": docxFooter,
	})

	passages, err := extractDOCX(bytes.NewReader(data))
	require.NoError(t, err)
	assert.Equal(t, []Passage{
		{Text: "First paragraph"},
		{Text: "Second paragraph"},
		{Text: "List item"},
		{Text: "Cell"},
		{Text: "Footer"},
		{Text: "Header"},
	}, passages)
}

func TestExtractDOCXUnsupported(t *testing.T) {
	t.Parallel()

	data := newZip(t, map[string]string{"word/other.xml": docxDocument})
	passages, err := extractDOCX(bytes.NewReader(data))
	require.ErrorIs(t, err, ErrUnsupported)
	assert.Nil(t, passages)
}

func newZip(t *testing.T, files map[string]string) []byte {
	t.Helper()

	var buffer bytes.Buffer

	writer := zip.NewWriter(&buffer)

	for name, content := range files {
		file, err := writer.Create(name)
		require.NoError(t, err)

		_, err = io.WriteString(file, content)
		require.NoError(t, err)
	}

	require.NoError(t, writer.Close())

	return buffer.Bytes()
}
