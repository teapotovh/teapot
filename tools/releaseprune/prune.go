package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/teapotovh/teapot/tools/release/version"
	"github.com/teapotovh/teapot/tools/util"
)

// ErrBadMaxAge reports that the maximum branch age is not positive.
var ErrBadMaxAge = errors.New("max age must be positive")

var (
	maxAge  = flag.Duration("max-age", 30*24*time.Hour, "delete release branches older than this duration")
	dryRun  = flag.Bool("dry-run", false, "print branches to delete, but do not delete them")
	verbose = flag.Bool("verbose", false, "print all executed commands")
)

const refsPrefix = "refs/heads/"

func main() {
	flag.Parse()

	if err := prune(); err != nil {
		fmt.Fprintln(os.Stderr, "release-prune: "+err.Error())
		os.Exit(1)
	}
}

func prune() error {
	if *maxAge <= 0 {
		return fmt.Errorf("%w: %s", ErrBadMaxAge, *maxAge)
	}

	util.SetVerbose(*verbose)

	root, err := util.WorkspaceRoot()
	if err != nil {
		return err
	}

	util.SetRoot(root)

	branches, err := remoteBranches()
	if err != nil {
		return err
	}

	for _, branch := range staleBranches(branches, time.Now().UTC(), *maxAge) {
		if *dryRun {
			fmt.Println(branch)
			continue
		}

		if _, err := util.GitRun(nil, "push", "origin", "--delete", branch); err != nil {
			return fmt.Errorf("deleting %s: %w", branch, err)
		}

		fmt.Println("deleted " + branch)
	}

	return nil
}

func remoteBranches() ([]string, error) {
	out, err := util.GitRun(nil, "ls-remote", "--heads", "origin", version.BranchPrefix+"*")
	if err != nil {
		return nil, err
	}

	var names []string

	for line := range strings.SplitSeq(out, "\n") {
		_, ref, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}

		name, ok := strings.CutPrefix(ref, refsPrefix)
		if !ok {
			continue
		}

		names = append(names, name)
	}

	return names, nil
}

func staleBranches(names []string, now time.Time, maxAge time.Duration) []string {
	latest, ok := version.LatestBranch(names)
	if !ok {
		return nil
	}

	cutoff := now.Add(-maxAge)

	var stale []string

	for _, name := range names {
		parsed, ok := version.ParseBranch(name)
		if !ok || !parsed.Before(latest) || !parsed.Time.Before(cutoff) {
			continue
		}

		stale = append(stale, name)
	}

	sort.Strings(stale)

	return stale
}
