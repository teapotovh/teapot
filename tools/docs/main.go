package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/tools/docs/builder"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "docs: "+err.Error())
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// Bazel sets this path when it runs the binary.
	root := os.Getenv("BUILD_WORKSPACE_DIRECTORY")

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	renderer, err := ui.NewRenderer(ui.RendererConfig{AssetPath: assetPath}, logger)
	if err != nil {
		return fmt.Errorf("error while creating renderer: %w", err)
	}

	b := builder.New(os.DirFS(filepath.Join(root, sourceDir)), renderer, appName, cnameFile)

	return b.Build(ctx, filepath.Join(root, outputDir), cname)
}
