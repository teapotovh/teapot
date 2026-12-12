package web

import (
	"os"
	"path"
	"strings"

	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/webauth"
)

// ViewEntry is a file or directory in a browse view.
type ViewEntry struct {
	Name string
	Path string
	Dir  bool
	Size uint64
}

// ViewSkeleton returns the production page skeleton.
func ViewSkeleton(auth *webauth.Auth, path string, body ui.Component) ui.Component {
	return skeleton{
		auth: auth,
		path: path,
		body: body,
	}
}

// ViewBrowse returns the production browse view.
func ViewBrowse(user, dir string, entries []ViewEntry) ui.Component {
	browseEntries := make([]entry, 0, len(entries))

	for _, viewEntry := range entries {
		mode := os.FileMode(0)
		if viewEntry.Dir {
			mode = os.ModeDir
		}

		browseEntries = append(browseEntries, entry{
			name: viewEntry.Name,
			path: viewEntry.Path,
			mode: mode,
			size: viewEntry.Size,
		})
	}

	return browse{
		path:     dir,
		user:     user,
		segments: pathSegments(user, dir),
		entries:  browseEntries,
	}
}

func pathSegments(user, dir string) []entry {
	segments := []entry{
		{
			name: user,
			path: "/",
			mode: os.ModeDir,
		},
	}

	var segmentPath string

	for segment := range strings.SplitSeq(dir, "/") {
		if segment == here {
			continue
		}

		segmentPath = path.Join(segmentPath, segment)
		segments = append(segments, entry{
			name: segment,
			path: segmentPath,
			mode: os.ModeDir,
		})
	}

	return segments
}
