package caldavtest

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/teapotovh/teapot/lib/webdav"
)

func TestAuthorization(t *testing.T) {
	t.Parallel()

	event := loadAppleFixture(t, fixtureDelete1, nil)

	t.Run("calendar query on root", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t)

		requireSuccess(t, putObject(t, srv, userTwo, calendarPath(userTwo)+"secret.ics", event))

		res := report(
			t,
			srv,
			"/",
			loadAppleFixture(t, "Resource/CalDAV/reports/basicquery/1.txt", nil),
			asUser(userOne),
			withDepth("1"),
		)
		require.Equal(t, http.StatusForbidden, res.Status, "body: %s", res.Body)
	})

	t.Run("multiget foreign href", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t)

		own := calendarPath(userOne) + "own.ics"
		foreign := calendarPath(userTwo) + "secret.ics"

		requireSuccess(t, putObject(t, srv, userOne, own, event))
		requireSuccess(t, putObject(t, srv, userTwo, foreign, event))

		body := fmt.Sprintf(
			`<C:calendar-multiget xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:caldav">`+
				`<D:prop><D:getetag/></D:prop>`+
				`<D:href>%s</D:href>`+
				`<D:href>%s</D:href>`+
				`</C:calendar-multiget>`,
			own,
			foreign,
		)

		res := report(t, srv, calendarPath(userOne), body, asUser(userOne))
		require.Equal(t, http.StatusMultiStatus, res.Status, "body: %s", res.Body)

		ms := parseMultiStatus(t, res.Body)

		ownResp, ok := ms.findResponse(own)
		require.True(t, ok, "body: %s", res.Body)
		ownProp, ok := ownResp.findPropstat(t, http.StatusOK)
		require.True(t, ok, "body: %s", res.Body)
		assert.NotNil(t, ownProp.Prop.GetETag)

		foreignResp, ok := ms.findResponse(foreign)
		require.True(t, ok, "body: %s", res.Body)
		require.NotEmpty(t, foreignResp.Status)
		assert.Equal(t, http.StatusNotFound, statusCode(t, foreignResp.Status))
		assert.Empty(t, foreignResp.PropStats)
	})

	t.Run("get and head foreign object", func(t *testing.T) {
		t.Parallel()

		for _, method := range []string{http.MethodGet, http.MethodHead} {
			t.Run(method, func(t *testing.T) {
				t.Parallel()

				srv := newTestServer(t)

				foreign := calendarPath(userTwo) + "secret.ics"
				requireSuccess(t, putObject(t, srv, userTwo, foreign, event))

				res := doRequest(t, srv, method, foreign, asUser(userOne))
				require.Equal(t, http.StatusNotFound, res.Status, "body: %s", res.Body)
			})
		}
	})

	t.Run("propfind foreign home set", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t)

		res := propFind(
			t,
			srv,
			calendarHome(userTwo),
			asUser(userOne),
			withDepth("0"),
			withBody(loadAppleFixture(t, fixturePropfinds1, nil)),
		)
		require.Equal(t, http.StatusNotFound, res.Status, "body: %s", res.Body)
	})

	t.Run("put foreign path", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t)

		foreign := calendarPath(userTwo) + "new.ics"

		res := putObject(t, srv, userOne, foreign, event)
		require.Equal(t, http.StatusForbidden, res.Status, "body: %s", res.Body)

		res = doRequest(t, srv, http.MethodGet, foreign, asUser(userTwo))
		require.Equal(t, http.StatusNotFound, res.Status, "body: %s", res.Body)
	})

	t.Run("delete foreign object", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t)

		foreign := calendarPath(userTwo) + "secret.ics"
		requireSuccess(t, putObject(t, srv, userTwo, foreign, event))

		res := deleteObject(t, srv, userOne, foreign)
		require.Equal(t, http.StatusForbidden, res.Status, "body: %s", res.Body)

		res = doRequest(t, srv, http.MethodGet, foreign, asUser(userTwo))
		require.Equal(t, http.StatusOK, res.Status, "body: %s", res.Body)
	})

	t.Run("proppatch foreign calendar", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t)

		res := doRequest(
			t,
			srv,
			webdav.MethodPropPatch,
			calendarPath(userTwo),
			asUser(userOne),
			withContentType(xmlContentType),
			withBody(loadAppleFixture(t, "Resource/CalDAV/proppatches/1.xml", nil)),
		)
		require.Equal(t, http.StatusForbidden, res.Status, "body: %s", res.Body)
	})

	t.Run("put outside calendar", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t)

		res := putObject(t, srv, userOne, calendarHome(userOne)+"orphan.ics", event)
		require.Equal(t, http.StatusConflict, res.Status, "body: %s", res.Body)
	})

	t.Run("put path similar to home set", func(t *testing.T) {
		t.Parallel()

		srv := newTestServer(t)

		res := putObject(t, srv, userOne, principal(userOne)+"/calendars2/orphan.ics", event)
		require.Equal(t, http.StatusForbidden, res.Status, "body: %s", res.Body)
	})
}
