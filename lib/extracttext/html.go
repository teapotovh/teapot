package extracttext

import (
	"errors"
	"fmt"
	"io"

	"golang.org/x/net/html"
)

const htmlBreakTag = "br"

type htmlTag uint8

const (
	htmlTagBlock htmlTag = 1 << iota
	htmlTagIgnored
	htmlTagVoid
)

var htmlTags = map[string]htmlTag{
	"area":       htmlTagVoid,
	"article":    htmlTagBlock,
	"aside":      htmlTagBlock,
	"base":       htmlTagVoid,
	"blockquote": htmlTagBlock,
	"body":       htmlTagBlock,
	"br":         htmlTagVoid,
	"col":        htmlTagVoid,
	"dd":         htmlTagBlock,
	"div":        htmlTagBlock,
	"dl":         htmlTagBlock,
	"dt":         htmlTagBlock,
	"embed":      htmlTagVoid,
	"figcaption": htmlTagBlock,
	"figure":     htmlTagBlock,
	"footer":     htmlTagBlock,
	"h1":         htmlTagBlock,
	"h2":         htmlTagBlock,
	"h3":         htmlTagBlock,
	"h4":         htmlTagBlock,
	"h5":         htmlTagBlock,
	"h6":         htmlTagBlock,
	"head":       htmlTagIgnored,
	"header":     htmlTagBlock,
	"hr":         htmlTagBlock | htmlTagVoid,
	"img":        htmlTagVoid,
	"input":      htmlTagVoid,
	"li":         htmlTagBlock,
	"link":       htmlTagVoid,
	"main":       htmlTagBlock,
	"meta":       htmlTagVoid,
	"nav":        htmlTagBlock,
	"noscript":   htmlTagIgnored,
	"ol":         htmlTagBlock,
	"p":          htmlTagBlock,
	"param":      htmlTagVoid,
	"pre":        htmlTagBlock,
	"script":     htmlTagIgnored,
	"section":    htmlTagBlock,
	"source":     htmlTagVoid,
	"style":      htmlTagIgnored,
	"svg":        htmlTagIgnored,
	"table":      htmlTagBlock,
	"td":         htmlTagBlock,
	"template":   htmlTagIgnored,
	"th":         htmlTagBlock,
	"tr":         htmlTagBlock,
	"track":      htmlTagVoid,
	"ul":         htmlTagBlock,
	"wbr":        htmlTagVoid,
}

type htmlState struct {
	passages  []Passage
	builder   passageBuilder
	skipDepth int
}

func extractHTML(reader io.Reader) ([]Passage, error) {
	tokenizer := html.NewTokenizer(reader)
	state := htmlState{passages: make([]Passage, 0)}
	offset := 0

	for {
		tokenType := tokenizer.Next()
		if tokenType == html.ErrorToken {
			err := tokenizer.Err()
			if errors.Is(err, io.EOF) {
				state.flush()
				return state.passages, nil
			}

			return nil, fmt.Errorf("could not parse html: %w", err)
		}

		raw := tokenizer.Raw()
		state.handleToken(tokenizer, tokenType, offset, raw)
		offset += len(raw)
	}
}

func (s *htmlState) handleToken(
	tokenizer *html.Tokenizer,
	tokenType html.TokenType,
	offset int,
	raw []byte,
) {
	switch tokenType {
	case html.TextToken:
		if s.skipDepth == 0 {
			s.builder.writeHTML(raw, offset)
		}
	case html.StartTagToken:
		s.handleStartTag(tokenizer.Token(), false, offset, offset+len(raw))
	case html.SelfClosingTagToken:
		s.handleStartTag(tokenizer.Token(), true, offset, offset+len(raw))
	case html.EndTagToken:
		s.handleEndTag(tokenizer.Token())
	case html.CommentToken, html.DoctypeToken, html.ErrorToken:
	}
}

func (s *htmlState) handleStartTag(token html.Token, selfClosing bool, start, end int) {
	name := token.Data
	tag := htmlTags[name]

	if s.skipDepth > 0 {
		if !selfClosing && tag&htmlTagVoid == 0 {
			s.skipDepth++
		}

		return
	}

	if tag&htmlTagIgnored != 0 {
		if !selfClosing && tag&htmlTagVoid == 0 {
			s.skipDepth = 1
		}

		return
	}

	if name == htmlBreakTag {
		s.builder.addSpace(start, end)
		return
	}

	if tag&htmlTagBlock != 0 {
		s.flush()
	}
}

func (s *htmlState) handleEndTag(token html.Token) {
	if s.skipDepth > 0 {
		s.skipDepth--
		return
	}

	if htmlTags[token.Data]&htmlTagBlock != 0 {
		s.flush()
	}
}

func (s *htmlState) flush() {
	s.passages = addMappedPassage(s.passages, &s.builder)
}
