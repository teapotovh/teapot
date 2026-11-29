package main

import (
	"encoding/xml"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/webdav/caldav"
	"github.com/teapotovh/teapot/service/calendar/store"
)

func TestCalendarMetadataMapsTypedProperties(t *testing.T) {
	t.Parallel()

	metadata, warnings := calendarMetadata(map[string]string{
		"tag":                                "VCALENDAR",
		"D:displayname":                      "Personal",
		"C:calendar-description":             "My calendar",
		"C:supported-calendar-component-set": "VEVENT, VJOURNAL,VTODO",
		"C:max-resource-size":                "1048576",
		"ICAL:calendar-color":                "#15296cff",
	})

	require.Empty(t, warnings)

	properties := caldav.NewCalendarProperties(metadata.Properties)
	require.Equal(t, "Personal", properties.DisplayName())
	require.Equal(t, "My calendar", properties.Description())
	require.Equal(t, "#15296cff", properties.Color())

	components, err := properties.SupportedComponentSet()
	require.NoError(t, err)
	require.Equal(t, []string{"VEVENT", "VJOURNAL", "VTODO"}, components)

	size, err := properties.MaxResourceSize()
	require.NoError(t, err)
	require.Equal(t, int64(1048576), size)
}

func TestCalendarMetadataKeepsDeadProperties(t *testing.T) {
	t.Parallel()

	metadata, warnings := calendarMetadata(map[string]string{
		"tag":                           "VCALENDAR",
		"ICAL:calendar-order":           "3",
		"{http://example.com/ns}custom": "a & b < c",
	})

	require.Empty(t, warnings)

	orderName := xml.Name{Space: appleNamespace, Local: "calendar-order"}
	customName := xml.Name{Space: "http://example.com/ns", Local: "custom"}

	require.Equal(t, `<calendar-order xmlns="http://apple.com/ns/ical/">3</calendar-order>`,
		metadata.Properties[orderName])
	require.Equal(t, `<custom xmlns="http://example.com/ns">a &amp; b &lt; c</custom>`,
		metadata.Properties[customName])
}

func TestCalendarMetadataSkipsEmptyValues(t *testing.T) {
	t.Parallel()

	metadata, warnings := calendarMetadata(map[string]string{
		"tag":                                "VCALENDAR",
		"D:displayname":                      "",
		"C:calendar-description":             "",
		"C:max-resource-size":                "0",
		"C:supported-calendar-component-set": " ",
	})

	require.Empty(t, warnings)
	require.Empty(t, metadata.Properties)
}

func TestCalendarMetadataRejectsUnknownPrefix(t *testing.T) {
	t.Parallel()

	_, warnings := calendarMetadata(map[string]string{
		"tag":      "VCALENDAR",
		"NOPE:key": "value",
	})

	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0], "invalid property key")
}

func TestCalendarMetadataRejectsInvalidSize(t *testing.T) {
	t.Parallel()

	metadata, warnings := calendarMetadata(map[string]string{
		"tag":                 "VCALENDAR",
		"C:max-resource-size": "not-a-number",
	})

	require.Empty(t, metadata.Properties)
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0], "invalid max-resource-size")
}

func TestSplitComponentSet(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{"VEVENT", "VTODO"}, splitComponentSet(" VEVENT , VTODO, "))
	require.Nil(t, splitComponentSet(""))
}

func TestPathConversion(t *testing.T) {
	t.Parallel()

	calendarPath := calendarStorePath("luca", "98388007-803d-42ed-a469-d1738618447a")
	require.Equal(t, store.Path("/luca/calendars/98388007-803d-42ed-a469-d1738618447a"), calendarPath)

	objectPath := objectStorePath(calendarPath, "event-uid.ics")
	require.Equal(t, store.Path("/luca/calendars/98388007-803d-42ed-a469-d1738618447a/event-uid.ics"), objectPath)
}

func TestNormalizeStorePath(t *testing.T) {
	t.Parallel()

	require.Equal(t, store.Path("/luca/calendars/calendar"), normalizeStorePath("/luca/calendars/calendar/"))
	require.Equal(t, store.Path("/luca/calendars/calendar"), normalizeStorePath("/luca//calendars/./calendar"))
}
