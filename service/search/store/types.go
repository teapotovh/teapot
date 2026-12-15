package store

import "encoding/json"

// Service identifies a service in the search index.
type Service int16

const (
	// ServiceUnspecified is an unknown service.
	ServiceUnspecified Service = 0
	// ServiceFiles is the files service.
	ServiceFiles Service = 1
)

// Document is one searchable document.
type Document struct {
	// Service is the service that owns the document.
	Service Service
	// ID is the service-defined document identifier.
	ID string
	// Version is the document version.
	Version string
	// Properties are the document properties as raw JSON.
	Properties json.RawMessage
	// Ref is the opaque service reference as raw JSON.
	Ref json.RawMessage
}

// Chunk is one searchable part of a document.
type Chunk struct {
	// Service is the service that owns the document.
	Service Service
	// ID is the document identifier.
	ID string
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
