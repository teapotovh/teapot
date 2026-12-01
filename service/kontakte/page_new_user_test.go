package kontakte

import (
	"testing"
)

func TestUsernameRegexp(t *testing.T) {
	t.Parallel()

	valid := []string{"alice", "alice.doe", "alice-doe", "alice_doe", "alice123"}
	invalid := []string{"", "Alice", "-alice", ".alice", "alice doe", "alice/doe"}

	for _, username := range valid {
		if !usernameRegexp.MatchString(username) {
			t.Errorf("username %q should be valid", username)
		}
	}

	for _, username := range invalid {
		if usernameRegexp.MatchString(username) {
			t.Errorf("username %q should be invalid", username)
		}
	}
}
