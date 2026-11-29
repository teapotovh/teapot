package main

import "errors"

var (
	errInvalidPropertyKey    = errors.New("invalid property key")
	errOrphanMetadata        = errors.New("metadata for unknown collection")
	errCollectionCycle       = errors.New("collection parent cycle")
	errMissingCollection     = errors.New("missing parent collection")
	errInvalidRootCollection = errors.New("root collection has a name")
	errEmptyCollectionName   = errors.New("non-root collection has an empty name")
	errInvalidCalendarPath   = errors.New("calendar collection is not a direct child of a user principal")
	errUnsupportedTag        = errors.New("unsupported collection tag")
	errInvalidCalendarData   = errors.New("invalid calendar data")
	errEmptyCalendarObject   = errors.New("calendar object has no components")
	errMixedUID              = errors.New("calendar object mixes component UIDs")
	errDuplicateUID          = errors.New("duplicate UID in calendar")
	errUnknownUser           = errors.New("unknown user")
	errNoUsersSelected       = errors.New("no users selected for migration")

	errMissingRadicaleURL    = errors.New("--radicale-url is required")
	errMissingCalendarURL    = errors.New("--calendar-url is required")
	errMissingS3URL          = errors.New("--s3-url is required with --apply")
	errInvalidLogLevel       = errors.New("invalid log level")
	errInvalidStep           = errors.New("invalid step")
	errMissingCalendarSchema = errors.New("calendar database is missing the calendars or object_refs table")
	errInvalidData           = errors.New("radicale data contains errors, fix them or pass --skip-invalid")
	errInvalidMetadata       = errors.New("invalid calendar metadata")
	errBackfillIncomplete    = errors.New("metadata backfill did not finish")
	errVerificationFailed    = errors.New("calendar store verification failed")
)
