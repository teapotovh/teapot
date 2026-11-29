package main

import (
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/teapotovh/teapot/lib/webdav/caldav"
	"github.com/teapotovh/teapot/service/calendar/store"
)

const (
	caldavNamespace = "urn:ietf:params:xml:ns:caldav"
	appleNamespace  = "http://apple.com/ns/ical/"
)

// radicaleNamespaces maps the prefixes used by Radicale to store WebDAV
// property keys onto their XML namespace.
var radicaleNamespaces = map[string]string{
	"C":        caldavNamespace,
	"CR":       "urn:ietf:params:xml:ns:carddav",
	"D":        "DAV:",
	"CS":       "http://calendarserver.org/ns/",
	"ICAL":     appleNamespace,
	"ME":       "http://me.com/_namespace/",
	"RADICALE": "http://radicale.org/ns/",
}

var (
	displayNameProperty     = xml.Name{Space: "DAV:", Local: "displayname"}
	descriptionProperty     = xml.Name{Space: caldavNamespace, Local: "calendar-description"}
	colorProperty           = xml.Name{Space: appleNamespace, Local: "calendar-color"}
	componentSetProperty    = xml.Name{Space: caldavNamespace, Local: "supported-calendar-component-set"}
	maxResourceSizeProperty = xml.Name{Space: caldavNamespace, Local: "max-resource-size"}
)

// deadProperty is the temporary representation used to build the XML value of
// a client-defined WebDAV property.
type deadProperty struct {
	XMLName xml.Name
	Value   string `xml:",chardata"`
}

// parsePropertyKey converts a Radicale metadata key into an XML name.
//
// Radicale stores properties with human-readable prefixes (for example
// "D:displayname" or "ICAL:calendar-color"). Properties in an unknown
// namespace are stored in Clark notation, for example
// "{http://example.com/ns}name".
func parsePropertyKey(key string) (xml.Name, error) {
	if after, ok := strings.CutPrefix(key, "{"); ok {
		namespace, local, found := strings.Cut(after, "}")
		if !found || namespace == "" || local == "" {
			return xml.Name{}, fmt.Errorf("%w: %q", errInvalidPropertyKey, key)
		}

		return xml.Name{Space: namespace, Local: local}, nil
	}

	prefix, local, found := strings.Cut(key, ":")
	if !found || prefix == "" || local == "" {
		return xml.Name{}, fmt.Errorf("%w: %q", errInvalidPropertyKey, key)
	}

	namespace, known := radicaleNamespaces[prefix]
	if !known {
		return xml.Name{}, fmt.Errorf("%w: unknown prefix %q in %q", errInvalidPropertyKey, prefix, key)
	}

	return xml.Name{Space: namespace, Local: local}, nil
}

// marshalDeadProperty encodes a textual property value as a standalone XML
// element. The calendar store keeps full XML values for every property, so a
// value must include its own namespace declaration.
func marshalDeadProperty(name xml.Name, value string) (string, error) {
	raw, err := xml.Marshal(deadProperty{XMLName: name, Value: value})
	if err != nil {
		return "", fmt.Errorf("could not marshal property %s: %w", name.Local, err)
	}

	return string(raw), nil
}

// calendarMetadata converts the Radicale metadata of a collection into the
// metadata expected by the calendar store.
//
// Every property is stored as a full XML value, keyed by its XML name. Known
// properties are encoded with the same helpers the CalDAV server uses, so the
// stored values are identical to values written through the API. All remaining
// properties are preserved as opaque XML so that clients keep seeing calendar
// order, time zone and any other custom attribute.
//
// The Radicale "tag" key is not a WebDAV property, so it is not migrated.
func calendarMetadata(radicale map[string]string) (store.CalendarMetadata, []string) {
	var warnings []string

	properties := caldav.NewCalendarProperties(nil)

	for key, value := range radicale {
		if key == "tag" {
			continue
		}

		name, err := parsePropertyKey(key)
		if err != nil {
			warnings = append(warnings, err.Error())

			continue
		}

		if err := setRadicaleProperty(&properties, name, value); err != nil {
			warnings = append(warnings, err.Error())
		}
	}

	return store.CalendarMetadata{Properties: properties.Values()}, warnings
}

// setRadicaleProperty converts one Radicale property value into its XML
// representation and stores it in properties.
func setRadicaleProperty(properties *caldav.CalendarProperties, name xml.Name, value string) error {
	switch name {
	case displayNameProperty:
		if value == "" {
			return nil
		}

		return properties.SetDisplayName(value)
	case descriptionProperty:
		if value == "" {
			return nil
		}

		return properties.SetDescription(value)
	case colorProperty:
		if value == "" {
			return nil
		}

		return properties.SetColor(value)
	case componentSetProperty:
		components := splitComponentSet(value)
		if len(components) == 0 {
			return nil
		}

		return properties.SetSupportedComponentSet(components)
	case maxResourceSizeProperty:
		size, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
		if err != nil {
			return fmt.Errorf("invalid max-resource-size %q: %w", value, err)
		}

		if size <= 0 {
			return nil
		}

		return properties.SetMaxResourceSize(size)
	default:
		raw, err := marshalDeadProperty(name, value)
		if err != nil {
			return err
		}

		properties.Set(name, raw)

		return nil
	}
}

// displayName returns the calendar display name stored in metadata.
func displayName(metadata store.CalendarMetadata) string {
	return caldav.NewCalendarProperties(metadata.Properties).DisplayName()
}

// splitComponentSet parses the comma-separated component list stored by
// Radicale.
func splitComponentSet(value string) []string {
	var components []string

	for component := range strings.SplitSeq(value, ",") {
		component = strings.TrimSpace(component)
		if component == "" {
			continue
		}

		components = append(components, component)
	}

	return components
}
