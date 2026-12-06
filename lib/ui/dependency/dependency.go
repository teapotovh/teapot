package dependency

import (
	"errors"
	"fmt"
	"strings"
)

type DependencyType uint8

const (
	DependencyTypeInvalid DependencyType = iota // should not be used
	DependencyTypeStyle
	DependencyTypeScript
	DependencyTypeIcon
)

var (
	ErrInvalidDependency     = errors.New("invalid dependency")
	ErrInvalidDependencyType = errors.New("invalid dependency type")
)

func ParseDependencyType(raw string) (DependencyType, error) {
	switch raw {
	case "style":
		return DependencyTypeStyle, nil
	case "script":
		return DependencyTypeScript, nil
	case "icon":
		return DependencyTypeIcon, nil
	default:
		return DependencyTypeInvalid, fmt.Errorf(
			"could not parse dependency type %q: %w",
			raw,
			ErrInvalidDependencyType,
		)
	}
}

func (dt DependencyType) String() string {
	switch dt {
	case DependencyTypeStyle:
		return "style"
	case DependencyTypeScript:
		return "script"
	case DependencyTypeIcon:
		return "icon"
	case DependencyTypeInvalid:
		return "invalid"
	}

	return "invalid"
}

// ContentType returns the MIME type used to serve the dependency.
func (dt DependencyType) ContentType() string {
	switch dt {
	case DependencyTypeStyle:
		return "text/css"
	case DependencyTypeScript:
		return "application/javascript"
	case DependencyTypeIcon:
		return "image/svg+xml"
	case DependencyTypeInvalid:
	}

	return ""
}

// Extension returns the file extension used for the dependency.
func (dt DependencyType) Extension() string {
	switch dt {
	case DependencyTypeStyle:
		return ".css"
	case DependencyTypeScript:
		return ".js"
	case DependencyTypeIcon:
		return ".svg"
	case DependencyTypeInvalid:
	}

	return ""
}

type Dependency struct {
	Type DependencyType
	Name string
}

type DependencyGraph map[Dependency][]Dependency

func ParseDependency(raw string) (Dependency, error) {
	parts := strings.Split(raw, ":")
	if len(parts) != 2 {
		return Dependency{}, ErrInvalidDependency
	}

	dt, err := ParseDependencyType(parts[0])
	if err != nil {
		return Dependency{}, err
	}

	name := parts[1]

	return Dependency{
		Type: dt,
		Name: name,
	}, nil
}

func (d Dependency) String() string {
	return fmt.Sprintf("%s:%s", d.Type, d.Name)
}
