package examples

import (
	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/webauth"
	filesweb "github.com/teapotovh/teapot/service/files/web"
)

func filesBrowsePage() ui.Component {
	return filesweb.ViewSkeleton(
		filesUserAuth(),
		filesweb.PathBrowse,
		filesweb.ViewBrowse("alice", ".", []filesweb.ViewEntry{
			{Name: "Documents", Path: "Documents", Dir: true},
			{Name: "notes.txt", Path: "notes.txt", Size: 2048},
			{Name: "photo.jpg", Path: "photo.jpg", Size: 512000},
		}),
	)
}

func filesUserAuth() *webauth.Auth {
	return &webauth.Auth{
		Username: "alice",
	}
}
