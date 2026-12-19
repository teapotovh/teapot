package search

import "encoding/json"

// Service identifies a service in the search index.
type Service int16

const (
	// ServiceUnspecified is an unknown service.
	ServiceUnspecified Service = 0
	// ServiceFiles is the files service.
	ServiceFiles Service = 1
)

// Identifier identifies a document in the search index.
type Identifier struct {
	// Service is the service that owns the document.
	Service Service
	// ID is the service-defined document identifier.
	ID string
}

// Document is one searchable document.
type Document struct {
	// Version is the document version.
	Version string
	// Properties are the document properties as raw JSON.
	Properties json.RawMessage
	// Ref is the opaque service reference as raw JSON.
	Ref json.RawMessage
}

// Chunk is one searchable part of a document.
type Chunk struct {
	// Ordinal is the position of the chunk in the document.
	Ordinal int
	// Text is the full text of the chunk.
	Text string
	// Embedding is the vector of the chunk.
	Embedding []float32
	// Position is the service-defined position as raw JSON.
	Position json.RawMessage
}

// Hit is one search match.
type Hit struct {
	// ID is the document identifier.
	ID string
	// Text is the matched text.
	Text string
	// Properties are the document properties as raw JSON.
	Properties json.RawMessage
	// Ref is the opaque service reference as raw JSON.
	Ref json.RawMessage
	// Position is the service-defined position as raw JSON.
	Position json.RawMessage
	// Score is the cosine similarity of the match.
	Score float32
}

// Cursor selects the page of a query. Set only one field.
type Cursor struct {
	// Limit is the maximum number of hits in the first page.
	Limit *int
	// Cursor continues a previous search.
	Cursor *string
}

// NewLimitCursor creates a cursor that limits the first page.
func NewLimitCursor(limit int) Cursor {
	return Cursor{Limit: &limit}
}

// Last reports whether the cursor is empty and marks the last page.
func (c Cursor) Last() bool {
	return c.Limit == nil && c.Cursor == nil
}

// Query asks for search hits.
type Query struct {
	// Service is the service to search.
	Service Service
	// Text is the query text.
	Text string
	// Properties is a hard filter on document properties as raw JSON.
	Properties json.RawMessage
	// Cursor selects the page of results.
	Cursor Cursor
}

// Results are the hits of one search page.
type Results struct {
	// Hits are the matches in this page.
	Hits []Hit
	// Cursor continues the search. Use Last to check for the last page.
	Cursor Cursor
}
