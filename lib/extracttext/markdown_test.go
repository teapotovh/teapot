package extracttext

import (
	"bytes"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractMarkdown(t *testing.T) {
	t.Parallel()

	input := "# Title\n\n" +
		"First *paragraph* with ![alt text](image.png) and [a link](https://example.com).\n\n" +
		"- item one\n" +
		"- item two\n\n" +
		"> quoted text\n\n" +
		"```go\nfmt.Println(\"hi\")\n\nfmt.Println(\"bye\")\n```\n\n" +
		"<script>alert(1)</script>\n"

	passages, err := extractMarkdown(iotest.OneByteReader(bytes.NewBufferString(input)))
	require.NoError(t, err)
	assert.Equal(t, []Passage{
		{Text: "Title"},
		{Text: "First paragraph with and a link."},
		{Text: "item one"},
		{Text: "item two"},
		{Text: "quoted text"},
		{Text: "fmt.Println(\"hi\") fmt.Println(\"bye\")"},
	}, passages)
}

func TestExtractMarkdownUnclosedFence(t *testing.T) {
	t.Parallel()

	passages, err := extractMarkdown(bytes.NewBufferString("```\ncode at eof\n"))
	require.NoError(t, err)
	assert.Equal(t, []Passage{{Text: "code at eof"}}, passages)
}
