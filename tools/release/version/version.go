package version

import (
	"regexp"
	"strings"
	"time"
)

const (
	// BranchPrefix starts every release branch name.
	BranchPrefix = "release/"
	tagPrefix    = "v0.0.0-"
	timeLayout   = "20060102150405"
)

var tagPattern = regexp.MustCompile(`^v0\.0\.0-(\d{14})-([0-9a-f]{12})$`)

// Version is a release version made from a UTC timestamp and a short commit.
type Version struct {
	Time   time.Time
	Commit string
}

// New makes a release version for a time and a short commit.
func New(at time.Time, commit string) Version {
	return Version{Time: at.UTC(), Commit: commit}
}

// Tag returns the release tag name.
func (v Version) Tag() string {
	return tagPrefix + v.Time.UTC().Format(timeLayout) + "-" + v.Commit
}

// Before reports whether v is older than other.
func (v Version) Before(other Version) bool {
	if !v.Time.Equal(other.Time) {
		return v.Time.Before(other.Time)
	}

	return v.Commit < other.Commit
}

// Branch returns the release branch name for a tag.
func Branch(tag string) string {
	return BranchPrefix + tag
}

// ParseTag parses a release tag.
func ParseTag(tag string) (Version, bool) {
	matches := tagPattern.FindStringSubmatch(tag)
	if matches == nil {
		return Version{}, false
	}

	at, err := time.Parse(timeLayout, matches[1])
	if err != nil {
		return Version{}, false
	}

	return Version{Time: at, Commit: matches[2]}, true
}

// ParseBranch parses a release branch.
func ParseBranch(branch string) (Version, bool) {
	tag, ok := strings.CutPrefix(branch, BranchPrefix)
	if !ok {
		return Version{}, false
	}

	return ParseTag(tag)
}

// LatestTag returns the newest release version from tag names.
func LatestTag(names []string) (Version, bool) {
	return latest(names, ParseTag)
}

// LatestBranch returns the newest release version from branch names.
func LatestBranch(names []string) (Version, bool) {
	return latest(names, ParseBranch)
}

func latest(names []string, parse func(string) (Version, bool)) (Version, bool) {
	var versions []Version

	for _, name := range names {
		if v, ok := parse(strings.TrimSpace(name)); ok {
			versions = append(versions, v)
		}
	}

	if len(versions) == 0 {
		return Version{}, false
	}

	latest := versions[0]

	for _, v := range versions[1:] {
		if latest.Before(v) {
			latest = v
		}
	}

	return latest, true
}
