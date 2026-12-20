package extracttext

import (
	"bytes"
	"strings"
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
	assertPassages(t, []Passage{
		{Text: "Title"},
		{Text: "First paragraph with and a link."},
		{Text: "item one"},
		{Text: "item two"},
		{Text: "quoted text"},
		{Text: "fmt.Println(\"hi\") fmt.Println(\"bye\")"},
	}, passages)

	ranges := []struct {
		passage   int
		chunk     string
		wantStart int
		wantEnd   int
	}{
		{
			passage:   1,
			chunk:     "paragraph",
			wantStart: strings.Index(input, "paragraph"),
			wantEnd:   strings.Index(input, "paragraph") + len("paragraph"),
		},
		{
			passage:   1,
			chunk:     "First paragraph",
			wantStart: strings.Index(input, "First"),
			wantEnd:   strings.Index(input, "paragraph") + len("paragraph"),
		},
		{
			passage:   1,
			chunk:     "a link",
			wantStart: strings.Index(input, "a link"),
			wantEnd:   strings.Index(input, "a link") + len("a link"),
		},
		{
			passage:   5,
			chunk:     "fmt.Println(\"bye\")",
			wantStart: strings.Index(input, "fmt.Println(\"bye\")"),
			wantEnd:   strings.Index(input, "fmt.Println(\"bye\")") + len("fmt.Println(\"bye\")"),
		},
	}

	for _, tc := range ranges {
		passage := passages[tc.passage]
		start := strings.Index(passage.Text, tc.chunk)
		require.GreaterOrEqual(t, start, 0)

		sourceStart, sourceEnd, ok := passage.SourceRange(start, start+len(tc.chunk))
		require.True(t, ok)
		assert.Equal(t, tc.wantStart, sourceStart)
		assert.Equal(t, tc.wantEnd, sourceEnd)
	}
}

func TestExtractMarkdownUnclosedFence(t *testing.T) {
	t.Parallel()

	passages, err := extractMarkdown(bytes.NewBufferString("```\ncode at eof\n"))
	require.NoError(t, err)
	assertPassages(t, []Passage{{Text: "code at eof"}}, passages)
}
