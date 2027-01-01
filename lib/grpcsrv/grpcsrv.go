package grpcsrv

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync/atomic"
	"time"

	"github.com/grpc-ecosystem/go-grpc-middleware/providers/prometheus"
	vtcodec "github.com/planetscale/vtprotobuf/codec/grpc"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/grpclog"

	"github.com/teapotovh/teapot/lib/observability"
	"github.com/teapotovh/teapot/lib/run"
)

type GRPCSrvConfig struct {
	Address       string
	ShutdownDelay time.Duration
}

type GRPCSrv struct {
	logger *slog.Logger

	inner   *grpc.Server
	running atomic.Bool
	metrics *prometheus.ServerMetrics
	tracer  *observability.MaybeTracer

	address       string
	shutdownDelay time.Duration
	services      []GRPCService
}

func NewGRPCSrv(config GRPCSrvConfig, logger *slog.Logger) (*GRPCSrv, error) {
	// Unfortunately, gRPC uses global configuration for its logger.
	grpclog.SetLoggerV2(&grpcLogger{logger: logger})

	metrics := prometheus.NewServerMetrics()

	g := GRPCSrv{
		logger: logger,

		metrics: metrics,
		tracer:  &observability.MaybeTracer{},

		address:       config.Address,
		shutdownDelay: config.ShutdownDelay,
	}

	return &g, nil
}

type GRPCService interface {
	// Register registers the service with the provided *grpc.Server
	Register(server *grpc.Server)
}

func (g *GRPCSrv) Register(name string, service GRPCService) {
	g.logger.Info("registering gRPC service", "name", name)
	g.services = append(g.services, service)
}

// runWithTimeout runs a function with the provided timeout, and
// returns true if the timeout was triggered.
func runWithTimeout(timeout time.Duration, fn func()) bool {
	done := make(chan struct{}, 1)
	defer close(done)

	go func() {
		fn()

		done <- struct{}{}
	}()

	select {
	case <-done:
		return false
	case <-time.After(timeout):
		return true
	}
}

// Run implements run.Runnable.
func (g *GRPCSrv) Run(step run.Step) (err error) {
	ctx := step.Context()
	g.inner = grpc.NewServer(
		grpc.ForceServerCodec(vtcodec.Codec{}),
		grpc.StreamInterceptor(g.metrics.StreamServerInterceptor()),
		grpc.UnaryInterceptor(g.metrics.UnaryServerInterceptor()),
		grpc.ChainUnaryInterceptor(tracerUnaryServerInterceptor(g.tracer)),
		grpc.ChainStreamInterceptor(tracerStreamServerInterceptor(g.tracer)),
		grpc.StatsHandler(otelgrpc.NewServerHandler(
			otelgrpc.WithTracerProvider(g.tracer.Provider()),
		)),
	)

	for _, service := range g.services {
		service.Register(g.inner)
	}

	lis, err := net.Listen("tcp", g.address)
	if err != nil {
		return fmt.Errorf("failed to listen on %q: %w", g.address, err)
	}
	defer func() {
		if e := lis.Close(); e != nil && !errors.Is(e, net.ErrClosed) {
			err = errors.Join(err, e)
		}
	}()

	// Buffered so the server goroutine can report its result and return even if
	// Run exits without receiving it.
	ch := make(chan error, 1)

	go func() {
		g.logger.Info("opening gRPC server", "address", g.address)
		g.running.Store(true)
		step.Notify()

		if err := g.inner.Serve(lis); err != nil {
			ch <- err
		}

		g.running.Store(false)
	}()

	for {
		select {
		case <-ctx.Done():
			if runWithTimeout(g.shutdownDelay, g.inner.GracefulStop) {
				g.logger.Warn("graceful shutdown timed out, force stopping the gRPC server")
			}

			g.inner.Stop()
			g.running.Store(false)

			return nil
		case err := <-ch:
			return fmt.Errorf("error while running the gRPC server: %w", err)
		}
	}
}

// WithTracing implements observability.Tracing.
func (g *GRPCSrv) WithTracing(tp trace.TracerProvider, tracer trace.Tracer) {
	g.tracer.Set(tp, tracer)
}
