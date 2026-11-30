package ui

import (
	"github.com/teapotovh/teapot/lib/ui/dependency"

	_ "embed"
)

// LogoSVG is the teapot logo in SVG format.
//
//go:embed logo.svg
var LogoSVG []byte

var favicon = dependency.Dependency{
	Type: dependency.DependencyTypeIcon,
	Name: "favicon",
}

func faviconDependencies() (map[dependency.Dependency][]byte, error) {
	return map[dependency.Dependency][]byte{favicon: LogoSVG}, nil
}
