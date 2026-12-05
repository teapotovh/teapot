package webauth

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLocalPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		ok   bool
	}{
		{name: "empty", raw: ""},
		{name: "absolute path", raw: "/users/luca", ok: true},
		{name: "absolute path with query", raw: "/files?path=a", ok: true},
		{name: "external URL", raw: "https://example.com/"},
		{name: "scheme relative URL", raw: "//example.com/"},
		{name: "triple slash URL", raw: "///example.com/"},
		{name: "backslash URL", raw: "/\\example.com/"},
		{name: "relative path", raw: "users/luca"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.ok, localPath(tt.raw))
		})
	}
}
