package main

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/s3cache"
	"github.com/teapotovh/teapot/service/calendar/store"
)

const (
	testRootID       = "00000000-0000-0000-0000-000000000000"
	testUserID       = "11111111-1111-1111-1111-111111111111"
	testCollectionID = "624fa7c6-653a-6b0d-0ffb-70495857c62c"
	testItemID       = "0d8d01ae-15be-4f61-97fd-b814c408a478"
	testItemHref     = "0D8D01AE-15BE-4F61-97FD-B814C408A478.ics"
	testCalendarPath = store.Path("/luca/calendars/" + testCollectionID)
	testObjectPath   = store.Path("/luca/calendars/" + testCollectionID + "/" + testItemID)
)

func newTestStorage(t *testing.T) *radicaleStorage {
	t.Helper()

	storage := &radicaleStorage{
		Collections: map[string]*radicaleCollection{
			testRootID: {
				ID:       testRootID,
				Modified: time.Now(),
				Name:     "",
				Metadata: map[string]string{},
			},
			testUserID: {
				ID:       testUserID,
				ParentID: testRootID,
				Name:     "luca",
				Metadata: map[string]string{},
			},
			testCollectionID: {
				ID:       testCollectionID,
				ParentID: testUserID,
				Name:     "624fa7c6-653a-6b0d-0ffb-70495857c62c",
				Metadata: map[string]string{
					"tag":           "VCALENDAR",
					"D:displayname": "University",
				},
			},
		},
	}

	require.NoError(t, storage.buildPaths())

	return storage
}

func TestBuildPathsUsesCollectionNames(t *testing.T) {
	t.Parallel()

	storage := newTestStorage(t)

	require.Equal(t, "", storage.Collections[testRootID].Path)
	require.Equal(t, "luca", storage.Collections[testUserID].Path)
	require.Equal(t, "luca/624fa7c6-653a-6b0d-0ffb-70495857c62c", storage.Collections[testCollectionID].Path)
}

func TestBuildPathsDetectsCycle(t *testing.T) {
	t.Parallel()

	storage := &radicaleStorage{
		Collections: map[string]*radicaleCollection{
			"a": {ID: "a", ParentID: "b", Name: "a"},
			"b": {ID: "b", ParentID: "a", Name: "b"},
		},
	}

	require.ErrorIs(t, storage.buildPaths(), errCollectionCycle)
}

func TestSkipUserFilter(t *testing.T) {
	t.Parallel()

	storage := newTestStorage(t)
	storage.Collections["mattia-id"] = &radicaleCollection{
		ID:       "mattia-id",
		ParentID: testRootID,
		Name:     "mattia",
		Metadata: map[string]string{},
	}

	require.NoError(t, storage.buildPaths())

	principals, err := principalCollections(storage, nil, []string{"luca"})
	require.NoError(t, err)
	require.Len(t, principals, 1)
	require.Equal(t, "mattia", principals[0].Name)

	_, err = principalCollections(storage, []string{"luca"}, []string{"luca"})
	require.ErrorIs(t, err, errNoUsersSelected)

	_, err = principalCollections(storage, nil, []string{"ghost"})
	require.ErrorIs(t, err, errUnknownUser)
}

func TestBuildPlanUsesRadicaleIDs(t *testing.T) {
	t.Parallel()

	storage := newTestStorage(t)
	storage.Items = []radicaleItem{{
		ID:           testItemID,
		CollectionID: testCollectionID,
		Modified:     time.Date(2026, 4, 19, 16, 17, 39, 278000000, time.UTC),
		Name:         testItemHref,
		Data:         []byte(testCalendar),
	}}

	plan, err := buildPlan(storage, nil, nil)
	require.NoError(t, err)
	require.False(t, plan.hasErrors())
	require.Len(t, plan.Calendars, 1)

	calendar := plan.Calendars[0]
	require.Equal(t, testCollectionID, calendar.Slug)
	require.Equal(t, "luca/624fa7c6-653a-6b0d-0ffb-70495857c62c", calendar.RadicalePath)
	require.Equal(t, testCalendarPath, calendar.Path)
	require.Equal(t, "University", displayName(calendar.Metadata))
	require.Equal(t, "VCALENDAR", calendar.Tag)
	require.Len(t, calendar.Items, 1)

	item := calendar.Items[0]
	require.Equal(t, testItemHref, item.Href)
	require.Equal(t, testObjectPath, item.Path)
	require.Equal(t, []string{"0D8D01AE-15BE-4F61-97FD-B814C408A478"}, item.UIDs)
	require.Equal(t, time.Date(2026, 4, 19, 16, 17, 39, 278000000, time.UTC), item.Object.ModTime)
	require.Contains(t, string(item.Object.Data), "UID:0D8D01AE-15BE-4F61-97FD-B814C408A478")
}

func TestMissingAndExtraObjects(t *testing.T) {
	t.Parallel()

	storage := newTestStorage(t)
	storage.Items = []radicaleItem{{
		ID:           testItemID,
		CollectionID: testCollectionID,
		Modified:     time.Now(),
		Name:         testItemHref,
		Data:         []byte(testCalendar),
	}}

	plan, err := buildPlan(storage, nil, nil)
	require.NoError(t, err)

	require.Equal(t, []string{string(testObjectPath)}, missingObjectPaths(plan))
	require.Empty(t, extraObjectPaths(plan))

	plan.ExistingObjects = map[string]existingObject{
		string(testObjectPath): {},
		"/luca/calendars/" + testCollectionID + "/client-created.ics":    {},
		"/luca/calendars/98388007-803d-42ed-a469-d1738618447a/event.ics": {},
	}

	require.Empty(t, missingObjectPaths(plan))
	require.Equal(t,
		[]string{"/luca/calendars/" + testCollectionID + "/client-created.ics"},
		extraObjectPaths(plan),
	)
}

func TestPrepareItemUsesItemID(t *testing.T) {
	t.Parallel()

	planned, err := prepareItem(testCalendarPath, radicaleItem{
		ID:       testItemID,
		Name:     testItemHref,
		Modified: time.Now(),
		Data:     []byte(testCalendar),
	})
	require.NoError(t, err)
	require.Equal(t, testObjectPath, planned.Path)
	require.Equal(t, testItemHref, planned.Href)
}

func TestPrepareItemPreservesRawData(t *testing.T) {
	t.Parallel()

	planned, err := prepareItem(testCalendarPath, radicaleItem{
		ID:       testItemID,
		Name:     testItemHref,
		Modified: time.Now(),
		Data:     []byte(testCalendar),
	})
	require.NoError(t, err)
	require.Equal(t, []byte(testCalendar), planned.Object.Data)
	require.Equal(t, s3cache.HashBytes([]byte(testCalendar)).String(), planned.Object.ETag)
}

func TestPrepareItemRejectsInvalidData(t *testing.T) {
	t.Parallel()

	_, err := prepareItem(testCalendarPath, radicaleItem{
		ID:   testItemID,
		Name: "broken.ics",
		Data: []byte("not a calendar"),
	})
	require.ErrorIs(t, err, errInvalidCalendarData)
}

func TestSameETag(t *testing.T) {
	t.Parallel()

	data := []byte("hello")
	md5sum := s3cache.HashBytes(data).String()

	require.True(t, sameETag(md5sum, data))
	require.True(t, sameETag(strings.ToUpper(md5sum), data))
	require.False(t, sameETag(md5sum+"-1", data))
	require.False(t, sameETag(md5sum+"-2", data))
	require.False(t, sameETag("deadbeef", data))
}

func TestObjectUIDs(t *testing.T) {
	t.Parallel()

	source := store.Object{Data: []byte(testCalendar)}

	calendar, err := source.Calendar()
	require.NoError(t, err)
	require.Equal(t, []string{"0D8D01AE-15BE-4F61-97FD-B814C408A478"}, objectUIDs(calendar))
}

const testCalendar = "BEGIN:VCALENDAR\r\n" +
	"VERSION:2.0\r\n" +
	"PRODID:-//Teapot//Test//EN\r\n" +
	"BEGIN:VEVENT\r\n" +
	"UID:0D8D01AE-15BE-4F61-97FD-B814C408A478\r\n" +
	"DTSTAMP:20260419T161739Z\r\n" +
	"DTSTART:20260420T100000Z\r\n" +
	"DTEND:20260420T110000Z\r\n" +
	"SUMMARY:Test event\r\n" +
	"END:VEVENT\r\n" +
	"END:VCALENDAR\r\n"
