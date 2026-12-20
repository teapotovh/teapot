package version

import (
	"testing"
	"time"
)

func TestGenerateAndParse(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.December, 20, 12, 15, 10, 0, time.UTC)
	v := New(at, "247bdeeef603")

	if got := v.Tag(); got != "v0.0.0-20261220121510-247bdeeef603" {
		t.Errorf("unexpected tag %s", got)
	}

	branch := Branch(v.Tag())
	if branch != "release/v0.0.0-20261220121510-247bdeeef603" {
		t.Errorf("unexpected branch %s", branch)
	}

	parsed, ok := ParseTag(v.Tag())
	if !ok {
		t.Fatal("could not parse generated tag")
	}

	if !parsed.Time.Equal(v.Time) || parsed.Commit != v.Commit {
		t.Errorf("expected %v, got %v", v, parsed)
	}

	parsed, ok = ParseBranch(branch)
	if !ok {
		t.Fatal("could not parse generated branch")
	}

	if !parsed.Time.Equal(v.Time) || parsed.Commit != v.Commit {
		t.Errorf("expected %v, got %v", v, parsed)
	}
}

func TestParseRejectsUnknownNames(t *testing.T) {
	t.Parallel()

	for _, name := range []string{
		"v0.0.0-test",
		"release/v0.0.0-test",
		"v0.0.0-20261220121510-1234",
		"v0.0.0-99999999999999-247bdeeef603",
		"release/v0.0.0-20261220121510-247bdeeef603",
	} {
		if name == "release/v0.0.0-20261220121510-247bdeeef603" {
			if _, ok := ParseTag(name); ok {
				t.Errorf("expected %s not to parse as a tag", name)
			}

			continue
		}

		if _, ok := ParseBranch(name); ok {
			t.Errorf("expected %s not to parse as a branch", name)
		}
	}
}

func TestLatest(t *testing.T) {
	t.Parallel()

	old := New(time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC), "aaaaaaaaaaaa")
	recent := New(time.Date(2026, time.December, 19, 0, 0, 0, 0, time.UTC), "bbbbbbbbbbbb")

	tags := []string{"not-a-tag", old.Tag(), recent.Tag()}

	latest, ok := LatestTag(tags)
	if !ok {
		t.Fatal("expected a latest tag")
	}

	if latest != recent {
		t.Errorf("expected %v, got %v", recent, latest)
	}

	latest, ok = LatestBranch([]string{"main", Branch(old.Tag()), Branch(recent.Tag())})
	if !ok {
		t.Fatal("expected a latest branch")
	}

	if latest != recent {
		t.Errorf("expected %v, got %v", recent, latest)
	}

	if _, ok := LatestTag([]string{"not-a-tag"}); ok {
		t.Error("expected no latest tag")
	}
}
