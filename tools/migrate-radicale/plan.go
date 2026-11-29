package main

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	ics "github.com/arran4/golang-ical"

	"github.com/teapotovh/teapot/lib/s3cache"
	"github.com/teapotovh/teapot/service/calendar/store"
)

const (
	severityError   = "error"
	severityWarning = "warning"
)

// migrationIssue is a problem found while planning the migration.
type migrationIssue struct {
	Severity string `json:"severity"`
	User     string `json:"user,omitempty"`
	Calendar string `json:"calendar,omitempty"`
	Href     string `json:"href,omitempty"`
	Message  string `json:"message"`
}

// plannedItem is a Radicale item ready to be written to the calendar store.
type plannedItem struct {
	Href    string
	Path    store.Path
	Object  store.Object
	UIDs    []string
	Skipped bool
}

// plannedCalendar is a Radicale calendar collection mapped onto a calendar
// store calendar. The slug is the Radicale collection ID, matching the
// convention used by the existing calendar data.
type plannedCalendar struct {
	User         string
	Slug         string
	Tag          string
	RadicalePath string
	Path         store.Path
	Metadata     store.CalendarMetadata
	Items        []plannedItem
	Warnings     []string
}

// plannedNonCalendar is a collection that is known to Radicale but is not a
// calendar. It is reported but never migrated.
type plannedNonCalendar struct {
	User         string
	Slug         string
	Tag          string
	RadicalePath string
	Path         store.Path
}

// existingObject is an object already stored in the calendar database.
type existingObject struct {
	ETag    string
	ModTime time.Time
}

// migrationPlan is the complete result of reading and converting the Radicale
// data. Building a plan never writes to the target store.
type migrationPlan struct {
	Users             []string
	Calendars         []plannedCalendar
	NonCalendars      []plannedNonCalendar
	Issues            []migrationIssue
	ExistingObjects   map[string]existingObject
	ExistingCalendars map[string]struct{}
}

func (plan *migrationPlan) hasErrors() bool {
	for _, issue := range plan.Issues {
		if issue.Severity == severityError {
			return true
		}
	}

	return false
}

// normalizeStorePath matches the path normalization performed by the calendar
// backend: paths do not have a trailing slash.
func normalizeStorePath(raw string) store.Path {
	return store.Path(strings.TrimRight(path.Clean(raw), "/"))
}

func calendarStorePath(user, slug string) store.Path {
	return normalizeStorePath("/" + user + "/calendars/" + slug)
}

func objectStorePath(calendarPath store.Path, href string) store.Path {
	return normalizeStorePath(string(calendarPath) + "/" + href)
}

// buildPlan converts the Radicale tree into calendar store calendars and
// objects. When users is not empty only those users are migrated, and users in
// skipUsers are always excluded.
func buildPlan(storage *radicaleStorage, users []string, skipUsers []string) (*migrationPlan, error) {
	plan := &migrationPlan{ExistingObjects: map[string]existingObject{}}

	principals, err := principalCollections(storage, users, skipUsers)
	if err != nil {
		return nil, err
	}

	principalsByUser := principalsByPath(principals)

	for _, principal := range principals {
		plan.Users = append(plan.Users, principal.Name)
	}

	itemsByCollection := map[string][]radicaleItem{}
	for _, item := range storage.Items {
		itemsByCollection[item.CollectionID] = append(itemsByCollection[item.CollectionID], item)
	}

	for _, collection := range storage.sortedCollections() {
		segments := splitRadicalePath(collection.Path)
		if len(segments) != 2 {
			if collection.Metadata["tag"] != "" {
				plan.Issues = append(plan.Issues, migrationIssue{
					Severity: severityError,
					User:     first(segments),
					Calendar: collection.Path,
					Message: fmt.Sprintf(
						"%v: calendar collection %q has %d path segments",
						errInvalidCalendarPath,
						collection.Path,
						len(segments),
					),
				})
			}

			continue
		}

		user := segments[0]
		if _, selected := principalsByUser[user]; !selected {
			continue
		}

		tag := collection.Metadata["tag"]
		slug := collection.ID
		calendarPath := calendarStorePath(user, slug)

		switch tag {
		case "VCALENDAR":
			planned := planCalendar(
				plan,
				collection,
				itemsByCollection[collection.ID],
				user,
				slug,
				calendarPath,
			)
			plan.Calendars = append(plan.Calendars, planned)
		case "":
			plan.Issues = append(plan.Issues, migrationIssue{
				Severity: severityWarning,
				User:     user,
				Calendar: collection.Path,
				Message:  "collection has no tag, skipping it",
			})
		default:
			plan.NonCalendars = append(plan.NonCalendars, plannedNonCalendar{
				User:         user,
				Slug:         slug,
				Tag:          tag,
				RadicalePath: collection.Path,
				Path:         calendarPath,
			})
			plan.Issues = append(plan.Issues, migrationIssue{
				Severity: severityWarning,
				User:     user,
				Calendar: collection.Path,
				Message:  fmt.Sprintf("%v: tag %s, skipping it", errUnsupportedTag, tag),
			})
		}
	}

	sort.Slice(plan.Calendars, func(i, j int) bool {
		return plan.Calendars[i].Path < plan.Calendars[j].Path
	})

	return plan, nil
}

func principalCollections(
	storage *radicaleStorage,
	wanted []string,
	excluded []string,
) ([]*radicaleCollection, error) {
	principals := []*radicaleCollection{}
	byPath := principalsByPath(principals)

	for _, collection := range storage.sortedCollections() {
		if len(splitRadicalePath(collection.Path)) != 1 {
			continue
		}

		principals = append(principals, collection)
		byPath[collection.Path] = collection
	}

	if len(principals) == 0 {
		return nil, fmt.Errorf("%w: radicale has no user collection", errUnknownUser)
	}

	selected := map[string]struct{}{}
	excludedSet := map[string]struct{}{}

	if len(wanted) == 0 {
		for _, principal := range principals {
			selected[principal.Path] = struct{}{}
		}
	} else {
		for _, user := range wanted {
			if _, ok := byPath[user]; !ok {
				return nil, fmt.Errorf("%w: %q", errUnknownUser, user)
			}

			selected[user] = struct{}{}
		}
	}

	for _, user := range excluded {
		if _, ok := byPath[user]; !ok {
			return nil, fmt.Errorf("%w: %q", errUnknownUser, user)
		}

		excludedSet[user] = struct{}{}
	}

	var result []*radicaleCollection

	for _, principal := range principals {
		if _, keep := selected[principal.Path]; !keep {
			continue
		}

		if _, drop := excludedSet[principal.Path]; drop {
			continue
		}

		result = append(result, principal)
	}

	if len(result) == 0 {
		return nil, errNoUsersSelected
	}

	return result, nil
}

func principalsByPath(principals []*radicaleCollection) map[string]*radicaleCollection {
	byPath := make(map[string]*radicaleCollection, len(principals))

	for _, principal := range principals {
		byPath[principal.Path] = principal
	}

	return byPath
}

// planCalendar converts the metadata and items of one Radicale calendar
// collection. Invalid items are recorded on the plan and marked as skipped.
func planCalendar(
	plan *migrationPlan,
	collection *radicaleCollection,
	items []radicaleItem,
	user string,
	slug string,
	calendarPath store.Path,
) plannedCalendar {
	metadata, warnings := calendarMetadata(collection.Metadata)

	planned := plannedCalendar{
		User:         user,
		Slug:         slug,
		Tag:          collection.Metadata["tag"],
		RadicalePath: collection.Path,
		Path:         calendarPath,
		Metadata:     metadata,
		Warnings:     warnings,
	}

	for _, warning := range warnings {
		plan.Issues = append(plan.Issues, migrationIssue{
			Severity: severityWarning,
			User:     user,
			Calendar: slug,
			Message:  warning,
		})
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].Name < items[j].Name
	})

	uidOwners := map[string][]string{}

	for _, item := range items {
		plannedItem, err := prepareItem(calendarPath, item)
		if err != nil {
			plan.Issues = append(plan.Issues, migrationIssue{
				Severity: severityError,
				User:     user,
				Calendar: slug,
				Href:     item.Name,
				Message:  err.Error(),
			})

			planned.Items = append(planned.Items, plannedItemSkipped(calendarPath, item.Name, item.ID))

			continue
		}

		for _, uid := range plannedItem.UIDs {
			uidOwners[uid] = append(uidOwners[uid], item.Name)
		}

		if len(plannedItem.UIDs) > 1 {
			plan.Issues = append(plan.Issues, migrationIssue{
				Severity: severityWarning,
				User:     user,
				Calendar: slug,
				Href:     item.Name,
				Message:  fmt.Sprintf("%v: %s", errMixedUID, strings.Join(plannedItem.UIDs, ", ")),
			})
		}

		planned.Items = append(planned.Items, plannedItem)
	}

	reportDuplicateUIDs(plan, user, slug, uidOwners)

	return planned
}

func plannedItemSkipped(calendarPath store.Path, href string, objectID string) plannedItem {
	return plannedItem{
		Href:    href,
		Path:    objectStorePath(calendarPath, objectID),
		Skipped: true,
	}
}

func reportDuplicateUIDs(
	plan *migrationPlan,
	user string,
	slug string,
	uidOwners map[string][]string,
) {
	for uid, owners := range uidOwners {
		if len(owners) < 2 {
			continue
		}

		plan.Issues = append(plan.Issues, migrationIssue{
			Severity: severityWarning,
			User:     user,
			Calendar: slug,
			Message:  fmt.Sprintf("%v %q is used by %s", errDuplicateUID, uid, strings.Join(owners, ", ")),
		})
	}
}

// prepareItem validates and prepares one Radicale item. The raw Radicale bytes
// are stored unchanged, matching the existing calendar data, and the item ID is
// used as the stable CalDAV resource path.
func prepareItem(calendarPath store.Path, item radicaleItem) (plannedItem, error) {
	source := store.Object{Data: item.Data}

	calendar, err := source.Calendar()
	if err != nil {
		return plannedItem{}, fmt.Errorf("%w: %w", errInvalidCalendarData, err)
	}

	if len(calendar.Components) == 0 {
		return plannedItem{}, errEmptyCalendarObject
	}

	uids := objectUIDs(calendar)

	objectPath := objectStorePath(calendarPath, item.ID)

	return plannedItem{
		Href: item.Name,
		Path: objectPath,
		Object: store.Object{
			Path:    objectPath,
			ModTime: item.Modified.UTC(),
			Data:    item.Data,
			ETag:    s3cache.HashBytes(item.Data).String(),
		},
		UIDs: uids,
	}, nil
}

// objectUIDs returns the UID of every component that has one. A valid CalDAV
// object contains a single UID shared by all its components, but Radicale
// accepts more, so mixed UIDs are only reported by the caller.
func objectUIDs(calendar *ics.Calendar) []string {
	var uids []string

	seen := map[string]struct{}{}

	for _, component := range calendar.Components {
		var uid string

		switch component := component.(type) {
		case *ics.VEvent:
			uid = component.Id()
		case *ics.VTodo:
			uid = component.Id()
		case *ics.VJournal:
			uid = component.Id()
		case *ics.VBusy:
			uid = component.Id()
		default:
			continue
		}

		if uid == "" {
			continue
		}

		if _, duplicate := seen[uid]; duplicate {
			continue
		}

		seen[uid] = struct{}{}

		uids = append(uids, uid)
	}

	return uids
}

func first(values []string) string {
	if len(values) == 0 {
		return ""
	}

	return values[0]
}
