package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"time"
)

// userSummary summarizes one migrated user.
type userSummary struct {
	User      string `json:"user"`
	Calendars int    `json:"calendars"`
	Objects   int    `json:"objects"`
	Skipped   int    `json:"skipped"`
}

// calendarSummary summarizes one migrated calendar.
type calendarSummary struct {
	User         string `json:"user"`
	Slug         string `json:"slug"`
	RadicalePath string `json:"radicalePath"`
	Path         string `json:"path"`
	Name         string `json:"name,omitempty"`
	Tag          string `json:"tag,omitempty"`
	Objects      int    `json:"objects"`
	Existing     int    `json:"existingObjects"`
	Missing      int    `json:"missingObjects"`
	Extra        int    `json:"extraObjects"`
}

// collectionSummary describes a Radicale collection that was not migrated.
type collectionSummary struct {
	User         string `json:"user"`
	RadicalePath string `json:"radicalePath"`
	Tag          string `json:"tag"`
}

// migrationReport is the machine-readable result of a dry run or an apply.
type migrationReport struct {
	GeneratedAt time.Time `json:"generatedAt"`
	Mode        string    `json:"mode"`

	RadicaleURL string `json:"radicaleUrl"`
	CalendarURL string `json:"calendarUrl"`

	Users              []userSummary       `json:"users"`
	Calendars          []calendarSummary   `json:"calendars"`
	SkippedCollections []collectionSummary `json:"skippedCollections,omitempty"`
	Issues             []migrationIssue    `json:"issues,omitempty"`

	MissingObjects []string `json:"missingObjects,omitempty"`
	ExtraObjects   []string `json:"extraObjects,omitempty"`
	ExtraCalendars []string `json:"extraCalendars,omitempty"`

	Applied *applyStats `json:"applied,omitempty"`

	Backfill *backfillStats `json:"backfill,omitempty"`
}

// writef writes formatted output and intentionally ignores the write error,
// since the summary is informational only.
func writef(writer io.Writer, format string, args ...any) {
	_, _ = fmt.Fprintf(writer, format, args...)
}

func newReport(plan *migrationPlan, mode, radicaleURL, calendarURL string) *migrationReport {
	diffs := differences(plan)

	report := &migrationReport{
		GeneratedAt:    time.Now().UTC(),
		Mode:           mode,
		RadicaleURL:    redactURL(radicaleURL),
		CalendarURL:    redactURL(calendarURL),
		Issues:         plan.Issues,
		MissingObjects: missingObjectPaths(plan),
		ExtraObjects:   extraObjectPaths(plan),
		ExtraCalendars: extraCalendarPaths(plan),
	}

	users := map[string]*userSummary{}
	calendarCount := map[string]int{}

	for _, calendar := range plan.Calendars {
		diff := diffs[string(calendar.Path)]

		summary := &calendarSummary{
			User:         calendar.User,
			Slug:         calendar.Slug,
			RadicalePath: calendar.RadicalePath,
			Path:         string(calendar.Path),
			Name:         displayName(calendar.Metadata),
			Tag:          calendar.Tag,
			Objects:      len(calendar.Items),
			Existing:     diff.Existing,
			Missing:      diff.Missing,
			Extra:        diff.Extra,
		}

		report.Calendars = append(report.Calendars, *summary)

		user, ok := users[calendar.User]
		if !ok {
			user = &userSummary{User: calendar.User}
			users[calendar.User] = user
		}

		calendarCount[calendar.User]++

		user.Objects += len(calendar.Items)

		for _, item := range calendar.Items {
			if item.Skipped {
				user.Skipped++
			}
		}
	}

	for _, collection := range plan.NonCalendars {
		report.SkippedCollections = append(report.SkippedCollections, collectionSummary{
			User:         collection.User,
			RadicalePath: collection.RadicalePath,
			Tag:          collection.Tag,
		})
	}

	for _, user := range plan.Users {
		summary := users[user]
		if summary == nil {
			summary = &userSummary{User: user}
		}

		summary.Calendars = calendarCount[user]
		report.Users = append(report.Users, *summary)
	}

	sort.Slice(report.Users, func(i, j int) bool {
		return report.Users[i].User < report.Users[j].User
	})

	return report
}

func (report *migrationReport) writeJSON(path string) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return fmt.Errorf("could not marshal report: %w", err)
	}

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("could not write report to %q: %w", path, err)
	}

	return nil
}

func (report *migrationReport) printSummary(writer io.Writer) {
	writef(writer, "mode: %s\n", report.Mode)
	writef(writer, "radicale: %s\n", report.RadicaleURL)
	writef(writer, "calendar: %s\n", report.CalendarURL)

	errorsFound := 0
	warningsFound := 0

	for _, issue := range report.Issues {
		switch issue.Severity {
		case severityError:
			errorsFound++
		case severityWarning:
			warningsFound++
		}
	}

	writef(writer, "users: %d, calendars: %d, issues: %d error(s), %d warning(s)\n",
		len(report.Users), len(report.Calendars), errorsFound, warningsFound)

	for _, user := range report.Users {
		writef(writer, "  user %-16s calendars=%-3d objects=%-5d skipped=%d\n",
			user.User, user.Calendars, user.Objects, user.Skipped)
	}

	for _, calendar := range report.Calendars {
		writef(writer, "  calendar %-48s name=%-24q objects=%-5d existing=%-5d missing=%-5d extra=%d\n",
			calendar.Path, calendar.Name, calendar.Objects, calendar.Existing, calendar.Missing, calendar.Extra)
	}

	for _, collection := range report.SkippedCollections {
		writef(writer, "  skipped radicale collection %-32s tag=%s\n", collection.RadicalePath, collection.Tag)
	}

	writef(writer, "missing objects: %d, extra objects: %d, extra calendars: %d\n",
		len(report.MissingObjects), len(report.ExtraObjects), len(report.ExtraCalendars))

	if report.Applied != nil {
		writef(writer,
			"applied: calendars created=%d updated=%d, objects created=%d updated=%d unchanged=%d skipped=%d\n",
			report.Applied.CalendarsCreated,
			report.Applied.CalendarsUpdated,
			report.Applied.ObjectsCreated,
			report.Applied.ObjectsUpdated,
			report.Applied.ObjectsUnchanged,
			report.Applied.ObjectsSkipped,
		)
	}

	if report.Backfill != nil {
		writef(writer, "backfill: scanned=%d current=%d legacy=%d converted=%d\n",
			report.Backfill.Scanned,
			report.Backfill.Current,
			report.Backfill.Legacy,
			report.Backfill.Converted,
		)
	}
}

func printIssues(writer io.Writer, issues []migrationIssue) {
	for _, issue := range issues {
		location := issue.Calendar
		if location == "" {
			location = issue.User
		}

		if issue.Href != "" {
			location += "/" + issue.Href
		}

		writef(writer, "%s: %s: %s\n", issue.Severity, location, issue.Message)
	}
}
