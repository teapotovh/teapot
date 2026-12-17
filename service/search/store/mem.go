package store

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/teapotovh/teapot/lib/run"
)

type memKey struct {
	service Service
	id      string
}

type memState struct {
	documents map[memKey]Document
	chunks    []Chunk
}

// Mem is an in-memory search store backend.
type Mem struct {
	mu    sync.Mutex
	state *memState

	metrics metrics
}

// NewMem creates an in-memory search store backend with the given documents and chunks.
func NewMem(documents []Document, chunks []Chunk) *Mem {
	m := Mem{
		state: &memState{
			documents: make(map[memKey]Document, len(documents)),
			chunks:    slices.Clone(chunks),
		},
	}

	for _, document := range documents {
		document.Properties = normalizeJSON(document.Properties)
		document.Ref = normalizeJSON(document.Ref)
		m.state.documents[memKey{service: document.Service, id: document.ID}] = document
	}

	for i := range m.state.chunks {
		m.state.chunks[i].Position = normalizeJSON(m.state.chunks[i].Position)
	}

	m.metrics.initMetrics(metricsBackendMem)

	return &m
}

// Search implements Store.
func (m *Mem) Search(
	_ context.Context,
	service Service,
	vector []float32,
	properties json.RawMessage,
	limit, offset int,
) (hits []Hit, err error) {
	start := time.Now()
	defer func() { m.metrics.observeOperation(metricsOperationSearch, start, err) }()

	var filter map[string]any

	if len(properties) > 0 {
		if err := json.Unmarshal(properties, &filter); err != nil {
			return nil, fmt.Errorf("error while decoding properties filter: %w", err)
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	for _, chunk := range m.state.chunks {
		if chunk.Service != service {
			continue
		}

		document, ok := m.state.documents[memKey{service: chunk.Service, id: chunk.ID}]
		if !ok {
			continue
		}

		if len(filter) > 0 {
			var documentProperties any
			if err := json.Unmarshal(document.Properties, &documentProperties); err != nil {
				return nil, fmt.Errorf("error while decoding document properties: %w", err)
			}

			if !containsJSON(documentProperties, filter) {
				continue
			}
		}

		hits = append(hits, Hit{
			ID:         chunk.ID,
			Text:       chunk.Text,
			Properties: document.Properties,
			Ref:        document.Ref,
			Position:   chunk.Position,
			Score:      cosineSimilarity(vector, chunk.Embedding),
		})
	}

	slices.SortStableFunc(hits, func(a, b Hit) int {
		if c := cmp.Compare(b.Score, a.Score); c != 0 {
			return c
		}

		return cmp.Compare(a.ID, b.ID)
	})

	if offset < 0 {
		offset = 0
	}

	if offset >= len(hits) {
		return []Hit{}, nil
	}

	hits = hits[offset:]

	if limit < len(hits) {
		hits = hits[:max(limit, 0)]
	}

	return hits, nil
}

// Ping implements Store.
func (m *Mem) Ping(_ context.Context) error {
	return nil
}

// Run implements run.Runnable.
func (m *Mem) Run(step run.Step) error {
	step.Notify()
	<-step.Context().Done()

	return nil
}

func normalizeJSON(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage(`{}`)
	}

	return raw
}

func containsJSON(value, filter any) bool {
	switch filter := filter.(type) {
	case map[string]any:
		object, ok := value.(map[string]any)
		if !ok {
			return false
		}

		for key, filterValue := range filter {
			value, ok := object[key]
			if !ok || !containsJSON(value, filterValue) {
				return false
			}
		}

		return true
	case []any:
		array, ok := value.([]any)
		if !ok {
			return false
		}

		for _, filterValue := range filter {
			found := false

			for _, value := range array {
				if containsJSON(value, filterValue) {
					found = true

					break
				}
			}

			if !found {
				return false
			}
		}

		return true
	default:
		return reflect.DeepEqual(value, filter)
	}
}

func cosineSimilarity(a, b []float32) float32 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}

	var dot, normA, normB float64

	for i, value := range a {
		dot += float64(value) * float64(b[i])
		normA += float64(value) * float64(value)
		normB += float64(b[i]) * float64(b[i])
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return float32(dot / (math.Sqrt(normA) * math.Sqrt(normB)))
}

// Ensure *Mem implements Store.
var _ Store = (*Mem)(nil)
