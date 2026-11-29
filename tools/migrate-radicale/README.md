# migrate-radicale

Migrates calendar data from the Radicale PostgreSQL storage (`radicale_sql`)
into the teapot calendar store (PostgreSQL metadata plus S3 blobs).

The migration is additive and idempotent:

- it creates or updates calendars and objects;
- it never deletes calendars or objects;
- it skips objects whose stored content and modification time already match;
- it reports extra objects (for example events created in the new service) but
  leaves them in place;
- it converts calendar metadata written in the old JSON format to the property
  map format (see [Metadata backfill](#metadata-backfill)).

Address books (`VADDRESSBOOK`) and subscribed collections are reported and
skipped.

## Steps

The tool runs two steps:

1. **import** copies calendars and objects from Radicale into the calendar
   store. It respects `--user` and `--skip-user`.
2. **backfill** converts every calendar metadata row from the old typed JSON
   format to the property map format. It ignores the user filter, because it is
   a storage format change and not a data import. It is idempotent and skips
   rows that already use the new format.

Both steps run with `--step all` (the default). Use `--step import` or
`--step backfill` to run one of them.

## Metadata backfill

Calendar properties are stored as full XML values in a single map, keyed by
XML name. Rows written before this format must be converted before the calendar
service starts reading them. Run the migration during downtime, and let the
backfill finish before the new calendar pods serve traffic.

The backfill reads every row, converts old typed fields (display name,
description, color, supported component set, maximum resource size) with the
same helpers the CalDAV server uses, copies dead properties unchanged, and
writes the row back. It then verifies that no old-format row remains.

`--step backfill` does not use Radicale, so `--radicale-url` is not required.

## Path conversion

The existing calendar data uses the following conventions, and the migration
matches them:

| Radicale                        | Calendar store                            |
| ------------------------------- | ----------------------------------------- |
| user collection name            | `/<user>`                                 |
| calendar collection ID          | `/<user>/calendars/<collection-id>`       |
| item ID                         | `/<user>/calendars/<collection-id>/<item-id>` |

The collection **name** is not used as the calendar slug. The collection ID is
used, so existing calendar rows keep their paths.

Item bytes are stored unchanged in S3 under the bucket configured with
`--s3-bucket`. The object ETag is whatever S3 reports for the upload. Calendar
metadata is converted from Radicale property keys into full XML property
values, keyed by XML name. Known properties (display name, description, color,
supported component set, maximum resource size) are encoded with the CalDAV
server helpers. Remaining properties such as `ICAL:calendar-order` and
`CALDAV:calendar-timezone` are stored as opaque XML.

## Usage

The Radicale database is always opened read-only. Without `--apply` the tool
only reads and prints a report.

```sh
bazel run //tools/migrate-radicale -- \
  --radicale-url "$RADICALE_DATABASE_URL" \
  --calendar-url "$CALENDAR_DATABASE_URL" \
  --skip-user mattia \
  --report /tmp/migration-dry-run.json
```

After reviewing the report, run the same command with `--apply` and the S3
endpoint:

```sh
bazel run //tools/migrate-radicale -- \
  --radicale-url "$RADICALE_DATABASE_URL" \
  --calendar-url "$CALENDAR_DATABASE_URL" \
  --skip-user mattia \
  --s3-url "$S3_URL_WITH_CREDENTIALS" \
  --s3-region garage \
  --s3-bucket calendar \
  --apply
```

This runs the import and then the metadata backfill. To run only the backfill,
for example after checking the calendar database:

```sh
bazel run //tools/migrate-radicale -- \
  --calendar-url "$CALENDAR_DATABASE_URL" \
  --step backfill \
  --apply
```

Use `--user` to migrate only the listed users. `--skip-user` always wins over
`--user`. Both flags accept comma-separated values or repeated flags.

## Flags

- `--radicale-url`: PostgreSQL URL of the Radicale database (required unless
  `--step backfill`).
- `--calendar-url`: PostgreSQL URL of the calendar database (required).
- `--user`: users to include (default: all).
- `--skip-user`: users to exclude.
- `--step`: `all`, `import` or `backfill` (default: `all`).
- `--apply`: write changes. Without it the tool is a dry run.
- `--skip-invalid`: skip items that cannot be parsed instead of aborting.
- `--report`: write a JSON report to this path.
- `--s3-url`: S3 endpoint URL with credentials (required with `--apply`).
- `--s3-region`: S3 region (default: `garage`).
- `--s3-bucket`: bucket for calendar blobs (default: `calendar`).
- `--s3-cache-path`: local cache directory (default: a temporary directory).
- `--log-level`: `debug`, `info`, `warn` or `error`.
- `--timeout`: overall timeout (default: 30 minutes).

## Safety

- The Radicale connection uses a read-only transaction with repeatable read.
- A dry run opens the calendar connection read-only as well.
- An apply verifies that every planned calendar and object exists afterwards.
- Existing objects are read from S3 before they are rewritten, so multipart
  ETags do not cause unnecessary uploads.
