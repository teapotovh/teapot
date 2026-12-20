package embed

import (
	"context"
	"errors"
	"fmt"

	"github.com/teapotovh/teapot/lib/grpcclnt"
	embedpb "github.com/teapotovh/teapot/proto/embed"
)

var (
	// ErrInvalidConfig reports a missing address.
	ErrInvalidConfig = errors.New("invalid config")
	// ErrNoEmbedding reports a query response without an embedding.
	ErrNoEmbedding = errors.New("no embedding returned")
)

// Config configures an embed client.
type Config struct {
	// Address is the gRPC address of the embed service.
	Address string
}

// Embedding is one embedded chunk.
type Embedding struct {
	// Vector is the embedding vector.
	Vector []float32
	// Text is the text that was embedded.
	Text string
}

// Client calls the embed gRPC service.
type Client struct {
	*grpcclnt.Client[embedpb.EmbedClient]
}

// NewClient creates an embed client.
func NewClient(config Config) (*Client, error) {
	if config.Address == "" {
		return nil, ErrInvalidConfig
	}

	return &Client{Client: grpcclnt.NewClient(config.Address, embedpb.NewEmbedClient)}, nil
}

// EmbedPassage returns the embeddings of a passage.
func (c *Client) EmbedPassage(ctx context.Context, text string) ([]Embedding, error) {
	response, err := c.API().EmbedPassage(ctx, &embedpb.EmbedPassageRequest{Text: text})
	if err != nil {
		return nil, fmt.Errorf("error while embedding passage: %w", err)
	}

	embeddings := make([]Embedding, 0, len(response.GetEmbeddings()))
	for _, embedding := range response.GetEmbeddings() {
		embeddings = append(embeddings, toEmbedding(embedding))
	}

	return embeddings, nil
}

// EmbedQuery returns the embedding of a query.
func (c *Client) EmbedQuery(ctx context.Context, text string) (Embedding, error) {
	response, err := c.API().EmbedQuery(ctx, &embedpb.EmbedQueryRequest{Text: text})
	if err != nil {
		return Embedding{}, fmt.Errorf("error while embedding query: %w", err)
	}

	embedding := response.GetEmbedding()
	if embedding == nil {
		return Embedding{}, ErrNoEmbedding
	}

	return toEmbedding(embedding), nil
}

func toEmbedding(embedding *embedpb.Embedding) Embedding {
	return Embedding{
		Vector: embedding.GetVector(),
		Text:   embedding.GetText(),
	}
}
