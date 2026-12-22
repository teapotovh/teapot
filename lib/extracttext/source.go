package extracttext

import (
	"bytes"
	"html"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const htmlEntityMaxLen = 64

type sourceSegment struct {
	textStart   int
	textEnd     int
	sourceStart int
	sourceEnd   int
}

type sourceMap struct {
	segments []sourceSegment
}

func (m sourceMap) rangeOf(start, end int) (int, int, bool) {
	if start < 0 || end <= start || len(m.segments) == 0 {
		return 0, 0, false
	}

	first := sort.Search(len(m.segments), func(i int) bool {
		return m.segments[i].textEnd > start
	})

	last := sort.Search(len(m.segments), func(i int) bool {
		return m.segments[i].textEnd >= end
	})
	if first == len(m.segments) || last == len(m.segments) {
		return 0, 0, false
	}

	sourceStart := m.segments[first].sourceStart
	if m.segments[first].sourceEnd-m.segments[first].sourceStart ==
		m.segments[first].textEnd-m.segments[first].textStart {
		sourceStart += start - m.segments[first].textStart
	}

	sourceEnd := m.segments[last].sourceEnd
	if m.segments[last].sourceEnd-m.segments[last].sourceStart ==
		m.segments[last].textEnd-m.segments[last].textStart {
		sourceEnd = m.segments[last].sourceStart + end - m.segments[last].textStart
	}

	return sourceStart, sourceEnd, true
}

type passageBuilder struct {
	text         strings.Builder
	segments     []sourceSegment
	pendingSpace bool
	spaceStart   int
	spaceEnd     int
}

func (b *passageBuilder) addSpace(start, end int) {
	if b.text.Len() == 0 {
		return
	}

	if !b.pendingSpace {
		b.pendingSpace = true
		b.spaceStart = start
	}

	b.spaceEnd = end
}

func (b *passageBuilder) writeRune(r rune, start, end int) {
	if unicode.IsSpace(r) {
		b.addSpace(start, end)

		return
	}

	if b.pendingSpace {
		b.writeText(" ", b.spaceStart, b.spaceEnd)
		b.pendingSpace = false
	}

	b.writeText(string(r), start, end)
}

func (b *passageBuilder) writeText(value string, start, end int) {
	textStart := b.text.Len()
	b.text.WriteString(value)

	length := len(value)

	if len(b.segments) > 0 {
		last := &b.segments[len(b.segments)-1]

		linear := last.sourceEnd-last.sourceStart == last.textEnd-last.textStart &&
			end-start == length
		if linear && last.textEnd == textStart && last.sourceEnd == start {
			last.textEnd += length
			last.sourceEnd = end

			return
		}
	}

	b.segments = append(b.segments, sourceSegment{
		textStart:   textStart,
		textEnd:     textStart + length,
		sourceStart: start,
		sourceEnd:   end,
	})
}

func (b *passageBuilder) writeRaw(raw []byte, sourceStart int) {
	for len(raw) > 0 {
		r, size := utf8.DecodeRune(raw)
		b.writeRune(r, sourceStart, sourceStart+size)
		raw = raw[size:]
		sourceStart += size
	}
}

func (b *passageBuilder) writeHTML(raw []byte, sourceStart int) {
	for offset := 0; offset < len(raw); {
		if raw[offset] == '&' {
			if end := bytes.IndexByte(raw[offset:], ';'); end > 0 && end <= htmlEntityMaxLen {
				token := string(raw[offset : offset+end+1])

				decoded := html.UnescapeString(token)
				if decoded != token {
					for _, r := range decoded {
						b.writeRune(r, sourceStart+offset, sourceStart+offset+end+1)
					}

					offset += end + 1

					continue
				}
			}
		}

		r, size := utf8.DecodeRune(raw[offset:])
		b.writeRune(r, sourceStart+offset, sourceStart+offset+size)
		offset += size
	}
}

func addMappedPassage(passages []Passage, builder *passageBuilder) []Passage {
	text := builder.text.String()
	source := sourceMap{segments: builder.segments}
	*builder = passageBuilder{}

	if len(text) == 0 {
		return passages
	}

	return append(passages, Passage{Text: text, source: source})
}
