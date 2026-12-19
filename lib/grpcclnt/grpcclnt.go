package grpcclnt

import (
	"errors"
	"fmt"

	vtcodec "github.com/planetscale/vtprotobuf/codec/grpc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	"github.com/teapotovh/teapot/lib/run"
)

// Client manages a typed gRPC client connection.
type Client[T any] struct {
	address   string
	newClient func(grpc.ClientConnInterface) T
	client    T
}

// NewClient creates a gRPC client for address.
func NewClient[T any](address string, newClient func(grpc.ClientConnInterface) T) *Client[T] {
	return &Client[T]{
		address:   address,
		newClient: newClient,
	}
}

// Run implements run.Runnable.
func (c *Client[T]) Run(step run.Step) (err error) {
	conn, err := grpc.NewClient(
		c.address,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithDefaultCallOptions(grpc.ForceCodec(vtcodec.Codec{})),
	)
	if err != nil {
		return fmt.Errorf("could not create gRPC client: %w", err)
	}

	defer func() {
		err = errors.Join(err, conn.Close())
	}()

	c.client = c.newClient(conn)

	step.Notify()

	<-step.Context().Done()

	return nil
}

// API returns the typed gRPC client.
func (c *Client[T]) API() T {
	return c.client
}

// Ensure *Client implements run.Runnable.
var _ run.Runnable = (*Client[any])(nil)
