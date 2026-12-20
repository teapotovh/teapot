package main

import (
	"slices"
	"testing"
	"time"
)

func TestStaleBranches(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 20, 3, 0, 0, 0, time.UTC)

	branches := []string{
		"main",
		"release/next",
		"release/v0.0.0-20261101000000-aaaaaaaaaaaa",
		"release/v0.0.0-20261119000000-bbbbbbbbbbbb",
		"release/v0.0.0-20261120030000-cccccccccccc",
		"release/v0.0.0-20261201000000-dddddddddddd",
		"release/v0.0.0-20261219000000-eeeeeeeeeeee",
		"release/v0.0.0-99999999999999-ffffffffffff",
	}

	want := []string{
		"release/v0.0.0-20261101000000-aaaaaaaaaaaa",
		"release/v0.0.0-20261119000000-bbbbbbbbbbbb",
	}

	got := staleBranches(branches, now, 30*24*time.Hour)

	if !slices.Equal(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}

func TestStaleBranchesKeepsLatest(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 20, 3, 0, 0, 0, time.UTC)

	branches := []string{
		"release/v0.0.0-20250101000000-aaaaaaaaaaaa",
		"release/v0.0.0-20260101000000-bbbbbbbbbbbb",
	}

	got := staleBranches(branches, now, 30*24*time.Hour)
	want := []string{"release/v0.0.0-20250101000000-aaaaaaaaaaaa"}

	if !slices.Equal(got, want) {
		t.Errorf("expected %v, got %v", want, got)
	}
}

func TestStaleBranchesNoReleaseBranches(t *testing.T) {
	t.Parallel()

	got := staleBranches([]string{"main", "feature/foo"}, time.Now(), 30*24*time.Hour)
	if len(got) != 0 {
		t.Errorf("expected no branches, got %v", got)
	}
}
