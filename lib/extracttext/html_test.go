package extracttext

import (
	"bytes"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractHTML(t *testing.T) {
	t.Parallel()

	input := `<!DOCTYPE html>
<html>
<head><title>Ignored title</title><style>p { color: red; }</style></head>
<body>
<!-- comment -->
<h1>Title</h1>
<p>First <b>bold</b> text.<br/>Next line.</p>
<ul><li>item one</li><li>item two</li></ul>
<img src="image.png" alt="alt text"/>
<script>alert(1)</script>
</body>
</html>`

	passages, err := extractHTML(iotest.OneByteReader(bytes.NewBufferString(input)))
	require.NoError(t, err)
	assertPassages(t, []Passage{
		{Text: "Title"},
		{Text: "First bold text. Next line."},
		{Text: "item one"},
		{Text: "item two"},
	}, passages)

	ranges := []struct {
		passage   int
		chunk     string
		wantStart int
		wantEnd   int
	}{
		{
			passage:   1,
			chunk:     "First bold text.",
			wantStart: strings.Index(input, "First <b>"),
			wantEnd:   strings.Index(input, "text.") + len("text."),
		},
		{
			passage:   1,
			chunk:     "Next line.",
			wantStart: strings.Index(input, "Next line."),
			wantEnd:   strings.Index(input, "Next line.") + len("Next line."),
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

func TestExtractHTMLEntities(t *testing.T) {
	t.Parallel()

	input := "<p>Tom &amp; Jerry</p>"

	passages, err := extractHTML(bytes.NewBufferString(input))
	require.NoError(t, err)
	assertPassages(t, []Passage{{Text: "Tom & Jerry"}}, passages)

	passage := passages[0]
	start := strings.Index(passage.Text, "&")
	require.GreaterOrEqual(t, start, 0)

	sourceStart, sourceEnd, ok := passage.SourceRange(start, start+1)
	require.True(t, ok)
	assert.Equal(t, strings.Index(input, "&amp;"), sourceStart)
	assert.Equal(t, strings.Index(input, "&amp;")+len("&amp;"), sourceEnd)
}
