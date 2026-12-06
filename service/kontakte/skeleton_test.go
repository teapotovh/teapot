package kontakte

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

func TestSkeletonActiveLink(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		href string
		page string
	}{
		{name: "users", path: PathUsers, href: PathUsers, page: PageUsers},
		{name: "user detail", path: PathUser("alice"), href: PathUsers, page: PageUsers},
		{name: "groups", path: PathGroup("admins"), href: PathGroups, page: PageGroups},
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

			html := buf.String()
			if !hasActiveLink(html, tt.href, tt.page) {
				t.Errorf("link %q is not marked active", tt.href)
			}

			for _, other := range []struct {
				href string
				page string
			}{
				{PathUsers, PageUsers},
				{PathGroups, PageGroups},
			} {
				if other.href == tt.href {
					continue
				}

				if hasActiveLink(html, other.href, other.page) {
					t.Errorf("link %q is incorrectly marked active", other.href)
				}
			}
		})
	}
}
