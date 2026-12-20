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

// ErrNoManifest reports that an image_push target has no deploy manifest.
var ErrNoManifest = errors.New("image_push target has no deploy manifest")

var (
	output  = flag.String("output", "", "path of the digests JSON file")
	verbose = flag.Bool("verbose", false, "print all executed commands")
)

const pushQuery = `filter(":push$", kind("image_push", //...))`

type queryAttr struct {
	Name  string `xml:"name,attr"`
	Value string `xml:"value,attr"`
}

type queryRule struct {
	Name  string      `xml:"name,attr"`
	Attrs []queryAttr `xml:"string"`
}

type queryResult struct {
	Rules []queryRule `xml:"rule"`
}

type manifestFile struct {
	image string
	path  string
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

func queryManifests() ([]manifestFile, error) {
	query, err := util.Query[queryResult](pushQuery)
	if err != nil {
		return nil, err
	}

	manifests := make([]manifestFile, 0, len(query.Rules))

	for _, rule := range query.Rules {
		image, ok := imageName(rule)
		if !ok {
			continue
		}

		path, err := queryManifest(rule.Name)
		if err != nil {
			return nil, err
		}

		manifests = append(manifests, manifestFile{image: image, path: path})
	}

	return manifests, nil
}

func imageName(rule queryRule) (string, bool) {
	var registry, repository string

	for _, attr := range rule.Attrs {
		switch attr.Name {
		case "registry":
			registry = attr.Value
		case "repository":
			repository = attr.Value
		}
	}

	if registry == "" || repository == "" {
		return "", false
	}

	return registry + "/" + repository, true
}

func queryManifest(target string) (string, error) {
	stdout, stderr, err := util.Run(
		nil,
		"bazel",
		"cquery",
		target,
		"--output=files",
		"--output_groups=deploy_manifest",
	)
	if err != nil {
		return "", fmt.Errorf("bazel cquery %s failed: %w, %s", target, err, stderr.String())
	}

	path := strings.TrimSpace(stdout.String())
	if path == "" {
		return "", fmt.Errorf("%w: %s", ErrNoManifest, target)
	}

	return path, nil
}

func collect(root string, manifests []manifestFile) (util.Digests, error) {
	collected := make(util.Digests, len(manifests))

	for _, manifest := range manifests {
		path := filepath.Join(root, manifest.path)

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

		collected[manifest.image] = digest
	}

	return collected, nil
}
