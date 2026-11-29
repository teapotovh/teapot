package main

import (
	"encoding/json"
	"encoding/xml"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/webdav/caldav"
	"github.com/teapotovh/teapot/service/calendar/store"
)

const legacyMetadataJSON = `{
  "name": "Personal",
  "description": "My calendar",
  "supported-component-set": ["VEVENT", "VTODO"],
  "max-resource-size": 1048576,
  "color": "#15296cff",
  "tag": "cached-tag",
  "dead-properties": [
    {
      "name": {"Space": "http://apple.com/ns/ical/", "Local": "calendar-order"},
      "value": "<calendar-order xmlns=\"http://apple.com/ns/ical/\">3</calendar-order>"
    }
  ]
}`

func TestDecodeCalendarMetadataConvertsLegacyRows(t *testing.T) {
	t.Parallel()

	current, properties, err := decodeCalendarMetadata([]byte(legacyMetadataJSON))
	require.NoError(t, err)
	require.False(t, current)

	decoded := caldav.NewCalendarProperties(properties)
	require.Equal(t, "Personal", decoded.DisplayName())
	require.Equal(t, "My calendar", decoded.Description())
	require.Equal(t, "#15296cff", decoded.Color())

	components, err := decoded.SupportedComponentSet()
	require.NoError(t, err)
	require.Equal(t, []string{"VEVENT", "VTODO"}, components)

	size, err := decoded.MaxResourceSize()
	require.NoError(t, err)
	require.Equal(t, int64(1048576), size)

	orderName := xml.Name{Space: "http://apple.com/ns/ical/", Local: "calendar-order"}
	require.Equal(t, `<calendar-order xmlns="http://apple.com/ns/ical/">3</calendar-order>`, properties[orderName])
}

func TestDecodeCalendarMetadataConvertsRawRadicaleKeys(t *testing.T) {
	t.Parallel()

	// Some old rows store raw Radicale property keys as top-level fields.
	raw := `{
		"tag": "VCALENDAR",
		"name": "Personal",
		"color": "#15296cff",
		"supported-component-set": ["VEVENT", "VTODO"],
		"ICAL:calendar-order": "3"
	}`

	current, properties, err := decodeCalendarMetadata([]byte(raw))
	require.NoError(t, err)
	require.False(t, current)

	orderName := xml.Name{Space: "http://apple.com/ns/ical/", Local: "calendar-order"}
	require.Equal(t, `<calendar-order xmlns="http://apple.com/ns/ical/">3</calendar-order>`, properties[orderName])

	decoded := caldav.NewCalendarProperties(properties)
	require.Equal(t, "Personal", decoded.DisplayName())
	require.Equal(t, "#15296cff", decoded.Color())
}

func TestDecodeCalendarMetadataSkipsCurrentRows(t *testing.T) {
	t.Parallel()

	properties := caldav.NewCalendarProperties(nil)
	require.NoError(t, properties.SetDisplayName("Work"))

	raw, err := json.Marshal(store.CalendarMetadata{Properties: properties.Values()})
	require.NoError(t, err)

	current, decoded, err := decodeCalendarMetadata(raw)
	require.NoError(t, err)
	require.True(t, current)
	require.Nil(t, decoded)
}

func TestEncodeCalendarMetadataRoundTrips(t *testing.T) {
	t.Parallel()

	properties := caldav.NewCalendarProperties(nil)
	require.NoError(t, properties.SetDisplayName("Work"))
	require.NoError(t, properties.SetSupportedComponentSet([]string{"VEVENT"}))

	encoded, err := encodeCalendarMetadata(properties.Values())
	require.NoError(t, err)

	var decoded store.CalendarMetadata
	require.NoError(t, json.Unmarshal(encoded, &decoded))
	require.Equal(t, properties.Values(), decoded.Properties)
}

func TestLegacyMetadataWithoutPropertiesIsConverted(t *testing.T) {
	t.Parallel()

	current, properties, err := decodeCalendarMetadata([]byte(`{}`))
	require.NoError(t, err)
	require.False(t, current)
	require.Empty(t, properties)
}

func TestCalendarMetadataMatchesLegacyConversion(t *testing.T) {
	t.Parallel()

	// A calendar created from Radicale metadata must have the same properties
	// as the same calendar read from a legacy row and converted.
	var legacy legacyCalendarMetadata
	require.NoError(t, json.Unmarshal([]byte(legacyMetadataJSON), &legacy))

	converted, err := legacyProperties(legacy)
	require.NoError(t, err)

	fromRadicale, warnings := calendarMetadata(map[string]string{
		"tag":                                "VCALENDAR",
		"D:displayname":                      "Personal",
		"C:calendar-description":             "My calendar",
		"C:supported-calendar-component-set": "VEVENT,VTODO",
		"C:max-resource-size":                "1048576",
		"ICAL:calendar-color":                "#15296cff",
		"ICAL:calendar-order":                "3",
	})

	require.Empty(t, warnings)
	require.Equal(t, fromRadicale.Properties, converted)
}
