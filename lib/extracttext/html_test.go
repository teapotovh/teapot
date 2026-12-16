package extracttext

import (
	"bytes"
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
	assert.Equal(t, []Passage{
		{Text: "Title"},
		{Text: "First bold text. Next line."},
		{Text: "item one"},
		{Text: "item two"},
	}, passages)
}
