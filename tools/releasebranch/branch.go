package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"sigs.k8s.io/yaml"

	"github.com/teapotovh/teapot/tools/util"

	_ "embed"
)

// ErrNoTag reports that no tag was given.
var ErrNoTag = errors.New("no tag given, pass -tag or set GITHUB_REF_NAME")

// ErrNoDigests reports that no image digests were provided.
var ErrNoDigests = errors.New("no image digests found, pass -digests")

// ErrBadDigest reports that an image digest does not use sha256.
var ErrBadDigest = errors.New("image digest is not a sha256 digest")

var (
	tag         = flag.String("tag", os.Getenv("GITHUB_REF_NAME"), "release tag")
	digestsFile = flag.String("digests", "", "JSON file with image digests by image name")
	verbose     = flag.Bool("verbose", false, "print all executed commands")
)

const (
	gitRepositoryFile = "deploy/release.yaml"
	versionsFile      = "deploy/versions/kustomization.yaml"
	branchPrefix      = "release/"
	commitPrefix      = "release "
	digestPrefix      = "sha256:"
	gitRepositoryName = "teapot"
	gitRepositoryNS   = "flux"
	botName           = "github-actions[bot]"
	botEmail          = "github-actions[bot]@users.noreply.github.com"
)

//go:embed gitrepository.yaml
var gitRepositoryTemplate []byte

type releaseData struct {
	Repo   string
	Branch string
}

func main() {
	flag.Parse()

	if err := branch(); err != nil {
		fmt.Fprintln(os.Stderr, "release-branch: "+err.Error())
		os.Exit(1)
	}
}

func branch() error {
	if *tag == "" {
		return ErrNoTag
	}

	util.SetVerbose(*verbose)

	root, err := util.WorkspaceRoot()
	if err != nil {
		return err
	}

	util.SetRoot(root)

	repo, err := util.Repository()
	if err != nil {
		return err
	}

	util.Phase("reading image digests")

	digests, err := readDigests(*digestsFile)
	if err != nil {
		return err
	}

	util.Phase("writing versions for " + *tag)

	if err := writeVersions(root, digests); err != nil {
		return err
	}

	if err := writeGitRepository(root, repo); err != nil {
		return err
	}

	util.Phase("committing branch " + branchPrefix + *tag)

	return commit()
}

func readDigests(path string) (map[string]string, error) {
	if path == "" {
		return nil, ErrNoDigests
	}

	data, err := os.ReadFile(path) //nolint:gosec
	if err != nil {
		return nil, fmt.Errorf("reading digests %s: %w", path, err)
	}

	return parseDigests(data)
}

func parseDigests(data []byte) (map[string]string, error) {
	var digests map[string]string

	if err := json.Unmarshal(data, &digests); err != nil {
		return nil, fmt.Errorf("could not parse digests: %w", err)
	}

	if len(digests) == 0 {
		return nil, ErrNoDigests
	}

	for image, digest := range digests {
		if !strings.HasPrefix(digest, digestPrefix) {
			return nil, fmt.Errorf("%w for %s: %q", ErrBadDigest, image, digest)
		}
	}

	return digests, nil
}

func writeVersions(root string, digests map[string]string) error {
	component := kustomization{
		APIVersion: componentAPIVersion,
		Kind:       componentKind,
	}

	names := make([]string, 0, len(digests))
	for name := range digests {
		names = append(names, name)
	}

	sort.Strings(names)

	for _, name := range names {
		component.Images = append(component.Images, kustomizeImage{Name: name, Digest: digests[name]})
	}

	data, err := yaml.Marshal(component)
	if err != nil {
		return fmt.Errorf("could not marshal versions: %w", err)
	}

	return write(root, versionsFile, data)
}

func writeGitRepository(root, repo string) error {
	data, err := render(gitRepositoryTemplate, gitRepositoryFile, releaseData{
		Repo:   repo,
		Branch: branchPrefix + *tag,
	})
	if err != nil {
		return err
	}

	return write(root, gitRepositoryFile, data)
}

func render(content []byte, name string, data releaseData) ([]byte, error) {
	tmpl, err := template.New(name).Parse(string(content))
	if err != nil {
		return nil, fmt.Errorf("could not parse %s: %w", name, err)
	}

	var b bytes.Buffer

	if err := tmpl.Execute(&b, data); err != nil {
		return nil, fmt.Errorf("could not execute %s: %w", name, err)
	}

	return b.Bytes(), nil
}

func write(root, name string, data []byte) error {
	path := filepath.Join(root, name)

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("could not create %s: %w", filepath.Dir(path), err)
	}

	if err := os.WriteFile(path, data, 0o644); err != nil { //nolint:gosec
		return fmt.Errorf("could not write %s: %w", path, err)
	}

	return nil
}

// commit creates the release branch at HEAD, stages every tracked change and
// pushes it. CI checkout leaves the push credentials in place.
func commit() error {
	branch := branchPrefix + *tag

	if _, err := util.GitRun(nil, "config", "user.name", botName); err != nil {
		return err
	}

	if _, err := util.GitRun(nil, "config", "user.email", botEmail); err != nil {
		return err
	}

	if _, err := util.GitRun(nil, "checkout", "-B", branch); err != nil {
		return err
	}

	if _, err := util.GitRun(nil, "add", "-u"); err != nil {
		return err
	}

	if _, err := util.GitRun(nil, "add", gitRepositoryFile); err != nil {
		return err
	}

	if _, err := util.GitRun(strings.NewReader(commitPrefix+*tag), "commit", "-F", "-"); err != nil {
		return err
	}

	if _, err := util.GitRun(nil, "push", "origin", branch); err != nil {
		return err
	}

	return nil
}
