package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/teapotovh/teapot/tools/util"
)

// ErrNoOutput reports that no output path was given.
var ErrNoOutput = errors.New("no output path given, pass -output")

// ErrNoOperations reports that a push manifest has no operations.
var ErrNoOperations = errors.New("manifest has no push operations")

// ErrNoDigest reports that a push manifest has no root digest.
var ErrNoDigest = errors.New("manifest has no root digest")

var (
	output  = flag.String("output", "", "path of the digests JSON file")
	verbose = flag.Bool("verbose", false, "print all executed commands")
)

const pushQuery = `filter(":push$", kind("image_push", //...))`

type imageConfiguration struct {
	Registry   string `json:"registry"`
	Repository string `json:"repository"`
}

type pushManifest struct {
	Operations []pushOperation `json:"operations"`
}

type pushOperation struct {
	Root descriptor `json:"root"`
}

type descriptor struct {
	Digest string `json:"digest"`
}

func main() {
	flag.Parse()

	if err := collectRun(); err != nil {
		fmt.Fprintln(os.Stderr, "collect-digests: "+err.Error())
		os.Exit(1)
	}
}

func collectRun() error {
	if *output == "" {
		return ErrNoOutput
	}

	util.SetVerbose(*verbose)

	root, err := util.WorkspaceRoot()
	if err != nil {
		return err
	}

	util.SetRoot(root)

	manifests, err := queryManifests()
	if err != nil {
		return err
	}

	collected, err := collect(root, manifests)
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(collected, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode digests: %w", err)
	}

	if err := os.WriteFile(*output, data, 0o644); err != nil { //nolint:gosec
		return fmt.Errorf("could not write %s: %w", *output, err)
	}

	return nil
}

func queryManifests() ([]string, error) {
	stdout, stderr, err := util.Run(
		nil,
		"bazel",
		"cquery",
		pushQuery,
		"--output=files",
		"--output_groups=deploy_manifest",
	)
	if err != nil {
		return nil, fmt.Errorf("bazel cquery failed: %w, %s", err, stderr.String())
	}

	var manifests []string

	for line := range strings.SplitSeq(strings.TrimSpace(stdout.String()), "\n") {
		if line != "" {
			manifests = append(manifests, line)
		}
	}

	return manifests, nil
}

func collect(root string, manifests []string) (util.Digests, error) {
	collected := make(util.Digests, len(manifests))

	for _, manifest := range manifests {
		path := filepath.Join(root, manifest)
		configPath := filepath.Join(root, strings.TrimSuffix(manifest, ".json")+".configuration.json")

		config, err := util.ReadJSON[imageConfiguration](configPath)
		if err != nil {
			return nil, fmt.Errorf("reading configuration: %w", err)
		}

		push, err := util.ReadJSON[pushManifest](path)
		if err != nil {
			return nil, fmt.Errorf("reading manifest: %w", err)
		}

		if len(push.Operations) == 0 {
			return nil, fmt.Errorf("%w: %s", ErrNoOperations, path)
		}

		digest := push.Operations[0].Root.Digest
		if digest == "" {
			return nil, fmt.Errorf("%w: %s", ErrNoDigest, path)
		}

		image := config.Registry + "/" + config.Repository
		collected[image] = digest
	}

	return collected, nil
}
