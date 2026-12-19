package embed

import (
	"context"
	"errors"
	"fmt"

	vtcodec "github.com/planetscale/vtprotobuf/codec/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/teapotovh/teapot/lib/run"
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
	config Config
	client embedpb.EmbedClient
}

// NewClient creates an embed client.
func NewClient(config Config) (*Client, error) {
	if config.Address == "" {
		return nil, ErrInvalidConfig
	}

	return &Client{config: config}, nil
}

// Run implements run.Runnable.
func (c *Client) Run(step run.Step) (err error) {
	conn, err := grpc.NewClient(
		c.config.Address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(vtcodec.Codec{})),
	)
	if err != nil {
		return fmt.Errorf("could not create embed gRPC client: %w", err)
	}

	defer func() {
		err = errors.Join(err, conn.Close())
	}()

	c.client = embedpb.NewEmbedClient(conn)

	step.Notify()

	<-step.Context().Done()

	return nil
}

// EmbedPassage returns the embeddings of a passage.
func (c *Client) EmbedPassage(ctx context.Context, text string) ([]Embedding, error) {
	response, err := c.client.EmbedPassage(ctx, &embedpb.EmbedPassageRequest{Text: text})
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
	response, err := c.client.EmbedQuery(ctx, &embedpb.EmbedQueryRequest{Text: text})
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

// Ensure *Client implements run.Runnable.
var _ run.Runnable = (*Client)(nil)
