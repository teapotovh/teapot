package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/teapotovh/teapot/lib/httpauth"
	"github.com/teapotovh/teapot/lib/s3cache"
	"github.com/teapotovh/teapot/lib/webdav/caldav"
	"github.com/teapotovh/teapot/service/calendar/backend"
	"github.com/teapotovh/teapot/service/calendar/store"
)

// applyStats summarizes the changes made to the calendar store.
type applyStats struct {
	CalendarsCreated int `json:"calendarsCreated"`
	CalendarsUpdated int `json:"calendarsUpdated"`
	ObjectsCreated   int `json:"objectsCreated"`
	ObjectsUpdated   int `json:"objectsUpdated"`
	ObjectsUnchanged int `json:"objectsUnchanged"`
	ObjectsSkipped   int `json:"objectsSkipped"`
}

// calendarDifferences describes how one planned calendar differs from what is
// already stored.
type calendarDifferences struct {
	Existing int
	Missing  int
	Extra    int
}

// missingObjectPaths returns the planned object paths that are not yet in the
// calendar store.
func missingObjectPaths(plan *migrationPlan) []string {
	var missing []string

	for _, calendar := range plan.Calendars {
		for _, item := range calendar.Items {
			if item.Skipped {
				continue
			}

			if _, ok := plan.ExistingObjects[string(item.Path)]; !ok {
				missing = append(missing, string(item.Path))
			}
		}
	}

	sort.Strings(missing)

	return missing
}

// extraObjectPaths returns objects that are stored inside a migrated calendar
// but are not part of the Radicale snapshot. These are not removed by the
// migration; they are reported so an operator can review them.
func extraObjectPaths(plan *migrationPlan) []string {
	desired := map[string]struct{}{}

	for _, calendar := range plan.Calendars {
		for _, item := range calendar.Items {
			desired[string(item.Path)] = struct{}{}
		}
	}

	var extra []string

	for _, calendar := range plan.Calendars {
		prefix := string(calendar.Path) + "/"

		for existing := range plan.ExistingObjects {
			if !strings.HasPrefix(existing, prefix) {
				continue
			}

			if _, ok := desired[existing]; !ok {
				extra = append(extra, existing)
			}
		}
	}

	sort.Strings(extra)

	return extra
}

// extraCalendarPaths returns calendars under a migrated user that do not exist
// in the Radicale snapshot.
func extraCalendarPaths(plan *migrationPlan) []string {
	desired := map[string]struct{}{}

	for _, calendar := range plan.Calendars {
		desired[string(calendar.Path)] = struct{}{}
	}

	var extra []string

	for existing := range plan.ExistingCalendars {
		if _, ok := desired[existing]; ok {
			continue
		}

		if belongsToMigratedUser(plan, existing) {
			extra = append(extra, existing)
		}
	}

	sort.Strings(extra)

	return extra
}

func belongsToMigratedUser(plan *migrationPlan, path string) bool {
	for _, user := range plan.Users {
		if strings.HasPrefix(path, "/"+user+"/calendars/") {
			return true
		}
	}

	return false
}

func differences(plan *migrationPlan) map[string]calendarDifferences {
	result := map[string]calendarDifferences{}

	for _, calendar := range plan.Calendars {
		prefix := string(calendar.Path) + "/"
		desired := map[string]struct{}{}

		for _, item := range calendar.Items {
			desired[string(item.Path)] = struct{}{}
		}

		diff := calendarDifferences{}

		for existing := range plan.ExistingObjects {
			if !strings.HasPrefix(existing, prefix) {
				continue
			}

			diff.Existing++

			if _, ok := desired[existing]; !ok {
				diff.Extra++
			}
		}

		for path := range desired {
			if _, ok := plan.ExistingObjects[path]; !ok {
				diff.Missing++
			}
		}

		result[string(calendar.Path)] = diff
	}

	return result
}

// sameStoredObject reports whether the stored object already has the same
// content and modification time as the planned object. The content is read
// from S3 because multipart ETags cannot be compared with a plain MD5.
func sameStoredObject(
	ctx context.Context,
	target store.Store,
	plan *migrationPlan,
	item plannedItem,
	logger *slog.Logger,
) (bool, error) {
	if _, ok := plan.ExistingObjects[string(item.Path)]; !ok {
		return false, nil
	}

	stored, err := target.GetCalendarObject(ctx, item.Path)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return false, nil
		}

		logger.Warn("could not read stored object, rewriting it", "path", item.Path, "err", err)

		return false, nil
	}

	return stored.ModTime.Equal(item.Object.ModTime) && bytes.Equal(stored.Data, item.Object.Data), nil
}

// unchanged reports whether the stored object already matches the planned
// object, so that a dry run can estimate how much work an apply would do. The
// comparison uses the stored ETag only; apply verifies the actual content.
func unchanged(plan *migrationPlan, item plannedItem) bool {
	existing, ok := plan.ExistingObjects[string(item.Path)]
	if !ok {
		return false
	}

	return sameETag(existing.ETag, item.Object.Data) && existing.ModTime.Equal(item.Object.ModTime)
}

// sameETag compares a plain (single-part) S3 ETag with the hash of data.
// Multipart ETags have a "-<part count>" suffix and cannot be compared with a
// content MD5, so they are treated as unknown.
func sameETag(etag string, data []byte) bool {
	if strings.Contains(etag, "-") {
		return false
	}

	return strings.EqualFold(etag, s3cache.HashBytes(data).String())
}

// logSampleDifferences logs details about the first few existing objects that
// differ from the Radicale snapshot. It is useful to diagnose serialization or
// timestamp mismatches.
func logSampleDifferences(plan *migrationPlan, logger *slog.Logger) {
	const maxSamples = 10

	samples := 0

	for _, calendar := range plan.Calendars {
		for _, item := range calendar.Items {
			if samples >= maxSamples {
				return
			}

			existing, ok := plan.ExistingObjects[string(item.Path)]
			if !ok || unchanged(plan, item) {
				continue
			}

			logger.Debug(
				"object differs",
				"path", item.Path,
				"existing_etag", existing.ETag,
				"raw_etag", s3cache.HashBytes(item.Object.Data).String(),
				"serialized_etag", serializedHash(item.Object.Data),
				"existing_mod_time", existing.ModTime,
				"planned_mod_time", item.Object.ModTime,
			)

			samples++
		}
	}
}

// serializedHash returns the hash of the calendar serialization used by the
// server, or an empty string if the data cannot be parsed.
func serializedHash(data []byte) string {
	source := store.Object{Data: data}

	calendar, err := source.Calendar()
	if err != nil {
		return ""
	}

	serialized, err := store.SerializeObject(caldav.CalendarObject{
		Path: "debug",
		Data: calendar,
	})
	if err != nil {
		return ""
	}

	return s3cache.HashBytes(serialized.Data).String()
}

// applyPlan writes the prepared plan into the calendar store. It only inserts
// and updates: objects that are not in Radicale are left untouched.
func applyPlan(
	ctx context.Context,
	target store.Store,
	plan *migrationPlan,
	logger *slog.Logger,
) (applyStats, error) {
	stats := applyStats{}

	for _, calendar := range plan.Calendars {
		created, err := target.PutCalendar(ctx, store.Calendar{
			Path:     calendar.Path,
			Metadata: calendar.Metadata,
		})
		if err != nil {
			return stats, fmt.Errorf("could not store calendar %q: %w", calendar.Path, err)
		}

		if created {
			stats.CalendarsCreated++

			logger.Info("created calendar", "path", calendar.Path)
		} else {
			stats.CalendarsUpdated++

			logger.Info("updated calendar", "path", calendar.Path)
		}

		for _, item := range calendar.Items {
			if item.Skipped {
				stats.ObjectsSkipped++

				logger.Warn("skipping invalid object", "path", item.Path)

				continue
			}

			same, err := sameStoredObject(ctx, target, plan, item, logger)
			if err != nil {
				return stats, err
			}

			if same {
				stats.ObjectsUnchanged++

				continue
			}

			created, err := target.PutCalendarObject(ctx, item.Object)
			if err != nil {
				return stats, fmt.Errorf("could not store object %q: %w", item.Path, err)
			}

			if created {
				stats.ObjectsCreated++
			} else {
				stats.ObjectsUpdated++
			}
		}
	}

	return stats, nil
}

// verifyPlan checks that every planned calendar and object is present in the
// calendar store after an apply. It only reads from the database.
func verifyPlan(
	ctx context.Context,
	pool *pgxpool.Pool,
	plan *migrationPlan,
	logger *slog.Logger,
) error {
	calendarPaths, err := readExistingCalendarPaths(ctx, pool)
	if err != nil {
		return err
	}

	objectPaths, err := readExistingObjects(ctx, pool)
	if err != nil {
		return err
	}

	expectedObjects := 0

	for _, calendar := range plan.Calendars {
		if _, ok := calendarPaths[string(calendar.Path)]; !ok {
			return fmt.Errorf("%w: %q", errVerificationFailed, calendar.Path)
		}

		for _, item := range calendar.Items {
			if item.Skipped {
				continue
			}

			expectedObjects++

			if _, ok := objectPaths[string(item.Path)]; !ok {
				return fmt.Errorf("%w: missing object %q", errVerificationFailed, item.Path)
			}
		}
	}

	logger.Info("verified calendar store", "calendars", len(plan.Calendars), "objects", expectedObjects)

	return nil
}

// verifyReadPath reads the migrated data through the same backend used by the
// CalDAV service. It lists calendars and objects and parses every iCalendar
// object, so a successful run proves that the service can serve the data.
func verifyReadPath(
	ctx context.Context,
	target store.Store,
	plan *migrationPlan,
	logger *slog.Logger,
) error {
	verifiedCalendars := 0
	verifiedObjects := 0

	for _, user := range plan.Users {
		userCtx := httpauth.NewAuthContext(ctx, &httpauth.Auth{Username: user})
		calBackend := backend.NewBackend(target, logger.With("component", "backend"))

		calendars, err := calBackend.ListCalendars(userCtx)
		if err != nil {
			return fmt.Errorf("%w: could not list calendars for user %q: %w", errVerificationFailed, user, err)
		}

		calendarsByPath := map[string]caldav.Calendar{}

		for _, calendar := range calendars {
			calendarsByPath[calendar.Path] = calendar
		}

		for _, planned := range plan.Calendars {
			if planned.User != user {
				continue
			}

			calendar, ok := calendarsByPath[string(planned.Path)]
			if !ok {
				return fmt.Errorf("%w: calendar %q is not listed by the backend", errVerificationFailed, planned.Path)
			}

			if err := compareCalendarMetadata(calendar, planned); err != nil {
				return err
			}

			objects, err := calBackend.ListCalendarObjects(userCtx, calendar.Path, &caldav.CalendarCompRequest{})
			if err != nil {
				return fmt.Errorf(
					"%w: could not list objects for calendar %q: %w",
					errVerificationFailed,
					planned.Path,
					err,
				)
			}

			objectsByPath := map[string]caldav.CalendarObject{}

			for _, object := range objects {
				objectsByPath[object.Path] = object
			}

			count, err := verifyObjects(objectsByPath, planned)
			if err != nil {
				return err
			}

			verifiedObjects += count
			verifiedCalendars++
		}
	}

	logger.Info("verified calendar read path", "calendars", verifiedCalendars, "objects", verifiedObjects)

	return nil
}

func verifyObjects(objectsByPath map[string]caldav.CalendarObject, planned plannedCalendar) (int, error) {
	verified := 0

	for _, item := range planned.Items {
		if item.Skipped {
			continue
		}

		object, ok := objectsByPath[string(item.Path)]
		if !ok {
			return verified, fmt.Errorf("%w: object %q is not listed by the backend", errVerificationFailed, item.Path)
		}

		if object.Data == nil {
			return verified, fmt.Errorf("%w: object %q has no parsed calendar data", errVerificationFailed, item.Path)
		}

		if !slices.Equal(objectUIDs(object.Data), item.UIDs) {
			return verified, fmt.Errorf("%w: object %q has unexpected UIDs", errVerificationFailed, item.Path)
		}

		if object.ETag == "" {
			return verified, fmt.Errorf("%w: object %q has no ETag", errVerificationFailed, item.Path)
		}

		verified++
	}

	return verified, nil
}

func compareCalendarMetadata(got caldav.Calendar, want plannedCalendar) error {
	wantProperties := caldav.NewCalendarProperties(want.Metadata.Properties)

	switch {
	case got.Properties.DisplayName() != wantProperties.DisplayName():
		return fmt.Errorf("%w: calendar %q name is %q, want %q",
			errVerificationFailed, want.Path, got.Properties.DisplayName(), wantProperties.DisplayName())
	case got.Properties.Description() != wantProperties.Description():
		return fmt.Errorf("%w: calendar %q description differs", errVerificationFailed, want.Path)
	case got.Properties.Color() != wantProperties.Color():
		return fmt.Errorf("%w: calendar %q color is %q, want %q",
			errVerificationFailed, want.Path, got.Properties.Color(), wantProperties.Color())
	}

	gotComponents, err := got.Properties.SupportedComponentSet()
	if err != nil {
		return fmt.Errorf("%w: calendar %q components: %w", errVerificationFailed, want.Path, err)
	}

	wantComponents, err := wantProperties.SupportedComponentSet()
	if err != nil {
		return fmt.Errorf("%w: calendar %q components: %w", errVerificationFailed, want.Path, err)
	}

	if !slices.Equal(gotComponents, wantComponents) {
		return fmt.Errorf("%w: calendar %q component set differs", errVerificationFailed, want.Path)
	}

	if !maps.Equal(got.Properties.Values(), wantProperties.Values()) {
		return fmt.Errorf("%w: calendar %q properties differ", errVerificationFailed, want.Path)
	}

	return nil
}
