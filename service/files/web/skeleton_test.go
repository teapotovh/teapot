package web

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	g "maragu.dev/gomponents"

	"github.com/teapotovh/teapot/lib/httpauth"
	"github.com/teapotovh/teapot/lib/ui"
)

func hasActiveLink(html, href, label string) bool {
	for anchor := range strings.SplitSeq(html, "<a ") {
		if !strings.Contains(anchor, `href="`+href+`"`) {
			continue
		}

		return strings.Contains(anchor, `aria-current="page"`) && strings.Contains(anchor, ">"+label+"</a>")
	}

	return false
}

func TestSkeletonBrowseLink(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		path   string
		active bool
	}{
		{name: "browse", path: PathBrowseDirAt("docs"), active: true},
		{name: "index", path: PathIndex, active: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := httptest.NewRequest(http.MethodGet, tt.path, nil)
			r = r.WithContext(httpauth.NewAuthContext(r.Context(), &httpauth.Auth{Username: "alice"}))

			component, err := Skeleton(r, ui.ComponentFunc(func(ui.Context) g.Node { return nil }))
			if err != nil {
				t.Fatalf("Skeleton: %v", err)
			}

			var buf bytes.Buffer
			if err := component.Render(testContext{}).Render(&buf); err != nil {
				t.Fatalf("Render: %v", err)
			}

			if got := hasActiveLink(buf.String(), PathBrowse, PageBrowse); got != tt.active {
				t.Errorf("Browse active = %t, want %t", got, tt.active)
			}
		})
	}
}
