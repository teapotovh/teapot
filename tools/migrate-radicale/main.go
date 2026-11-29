package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	flag "github.com/spf13/pflag"

	"github.com/teapotovh/teapot/lib/s3cache"
	"github.com/teapotovh/teapot/service/calendar/store"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "migrate-radicale: "+err.Error())
		os.Exit(1)
	}
}

const (
	stepAll      = "all"
	stepImport   = "import"
	stepBackfill = "backfill"
)

func validStep(step string) bool {
	switch step {
	case stepAll, stepImport, stepBackfill:
		return true
	default:
		return false
	}
}

//nolint:gocyclo // flag setup and the migration steps are easier to follow together.
func run(args []string) error {
	flags := flag.NewFlagSet("migrate-radicale", flag.ContinueOnError)

	radicaleURL := flags.String("radicale-url", "", "PostgreSQL URL of the Radicale database (read-only)")
	calendarURL := flags.String("calendar-url", "", "PostgreSQL URL of the calendar database")
	users := flags.StringSlice("user", nil, "users to migrate (default: all users)")
	skipUsers := flags.StringSlice("skip-user", nil, "users to exclude from the migration")
	step := flags.String("step", stepAll, "step to run: all, import or backfill")
	apply := flags.Bool("apply", false, "write changes to the calendar store (default is a dry run)")
	skipInvalid := flags.Bool("skip-invalid", false, "skip items that cannot be parsed instead of aborting")
	reportPath := flags.String("report", "", "write a JSON report to this path")

	s3URL := flags.String("s3-url", "", "S3 endpoint URL with credentials")
	s3Region := flags.String("s3-region", "garage", "S3 region")
	s3Bucket := flags.String("s3-bucket", "calendar", "S3 bucket holding calendar blobs")
	s3CachePath := flags.String("s3-cache-path", "", "local S3 cache directory (default: a temporary directory)")

	logLevel := flags.String("log-level", "info", "log level: debug, info, warn or error")
	timeout := flags.Duration("timeout", 30*time.Minute, "overall migration timeout")

	if err := flags.Parse(args); err != nil {
		return fmt.Errorf("could not parse flags: %w", err)
	}

	if !validStep(*step) {
		return fmt.Errorf("%w: %q", errInvalidStep, *step)
	}

	if *calendarURL == "" {
		return errMissingCalendarURL
	}

	if *step != stepBackfill && *radicaleURL == "" {
		return errMissingRadicaleURL
	}

	if *step != stepBackfill && *apply && *s3URL == "" {
		return errMissingS3URL
	}

	logger, err := newLogger(*logLevel)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	mode := "dry-run"
	if *apply {
		mode = "apply"
	}

	if *step == stepBackfill {
		return runBackfill(ctx, *calendarURL, *reportPath, mode, *apply, logger)
	}

	logger.Info("reading radicale database", "mode", mode)

	radicalePool, err := openPool(ctx, *radicaleURL, true)
	if err != nil {
		return err
	}

	defer radicalePool.Close()

	storage, err := readRadicale(ctx, radicalePool)
	if err != nil {
		return err
	}

	plan, err := buildPlan(storage, *users, *skipUsers)
	if err != nil {
		return err
	}

	logger.Info("reading calendar database", "mode", mode)

	calendarPool, err := openPool(ctx, *calendarURL, !*apply)
	if err != nil {
		return err
	}

	defer calendarPool.Close()

	if err := checkCalendarSchema(ctx, calendarPool); err != nil {
		return err
	}

	existing, err := readExistingObjects(ctx, calendarPool)
	if err != nil {
		return err
	}

	existingCalendars, err := readExistingCalendarPaths(ctx, calendarPool)
	if err != nil {
		return err
	}

	plan.ExistingObjects = existing
	plan.ExistingCalendars = existingCalendars

	logSampleDifferences(plan, logger)

	report := newReport(plan, mode, *radicaleURL, *calendarURL)

	if !*apply {
		if *step == stepAll {
			stats, err := backfillProperties(ctx, calendarPool, false, logger.With("component", "backfill"))
			if err != nil {
				return err
			}

			report.Backfill = &stats
		}

		report.printSummary(os.Stdout)
		printIssues(os.Stderr, report.Issues)

		if plan.hasErrors() && !*skipInvalid {
			return errInvalidData
		}

		logger.Info("dry run finished, no changes were written")

		return report.writeJSONIfRequested(*reportPath)
	}

	report.printSummary(os.Stdout)
	printIssues(os.Stderr, report.Issues)

	if plan.hasErrors() && !*skipInvalid {
		return errInvalidData
	}

	stats, err := runApply(
		ctx,
		calendarPool,
		plan,
		*s3URL,
		*s3Region,
		*s3Bucket,
		*s3CachePath,
		logger,
	)
	if err != nil {
		return err
	}

	report.Applied = &stats

	if *step == stepAll {
		backfilled, err := backfillProperties(ctx, calendarPool, true, logger.With("component", "backfill"))
		if err != nil {
			return err
		}

		report.Backfill = &backfilled
	}

	report.printSummary(os.Stdout)

	return report.writeJSONIfRequested(*reportPath)
}

// runBackfill runs only the calendar metadata format conversion. It does not
// read Radicale and it does not apply the user filter.
func runBackfill(
	ctx context.Context,
	calendarURL string,
	reportPath string,
	mode string,
	apply bool,
	logger *slog.Logger,
) error {
	pool, err := openPool(ctx, calendarURL, !apply)
	if err != nil {
		return err
	}

	defer pool.Close()

	if err := checkCalendarSchema(ctx, pool); err != nil {
		return err
	}

	stats, err := backfillProperties(ctx, pool, apply, logger.With("component", "backfill"))
	if err != nil {
		return err
	}

	report := newReport(&migrationPlan{}, stepBackfill, "", calendarURL)
	report.Backfill = &stats
	report.printSummary(os.Stdout)

	return report.writeJSONIfRequested(reportPath)
}

func runApply(
	ctx context.Context,
	calendarPool *pgxpool.Pool,
	plan *migrationPlan,
	s3URL string,
	s3Region string,
	s3Bucket string,
	s3CachePath string,
	logger *slog.Logger,
) (applyStats, error) {
	blob, cleanup, err := newBlob(s3URL, s3Region, s3Bucket, s3CachePath, logger)
	if err != nil {
		return applyStats{}, err
	}

	defer cleanup()

	target, err := store.NewOnline(calendarPool, blob, logger.With("component", "store"))
	if err != nil {
		return applyStats{}, fmt.Errorf("could not create calendar store: %w", err)
	}

	stats, err := applyPlan(ctx, target, plan, logger.With("component", "migrate"))
	if err != nil {
		return stats, err
	}

	if err := verifyPlan(ctx, calendarPool, plan, logger.With("component", "verify")); err != nil {
		return stats, err
	}

	if err := verifyReadPath(ctx, target, plan, logger.With("component", "verify")); err != nil {
		return stats, err
	}

	return stats, nil
}

func newBlob(
	s3URL string,
	s3Region string,
	s3Bucket string,
	cachePath string,
	logger *slog.Logger,
) (s3cache.Blob, func(), error) {
	client, err := s3cache.NewClient(s3URL, s3Region, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("could not create S3 client: %w", err)
	}

	cleanup := func() {}

	if cachePath == "" {
		cachePath, err = os.MkdirTemp("", "migrate-radicale-cache-*")
		if err != nil {
			return nil, nil, fmt.Errorf("could not create temporary S3 cache directory: %w", err)
		}

		cleanup = func() { _ = os.RemoveAll(cachePath) }
	}

	blob, err := s3cache.NewS3Cache(
		s3cache.S3CacheConfig{Path: cachePath, Bucket: s3Bucket},
		client,
		logger.With("component", "s3cache"),
	)
	if err != nil {
		cleanup()

		return nil, nil, fmt.Errorf("could not create S3 cache: %w", err)
	}

	return blob, cleanup, nil
}

func newLogger(levelText string) (*slog.Logger, error) {
	var level slog.Level

	if err := level.UnmarshalText([]byte(levelText)); err != nil {
		return nil, fmt.Errorf("%w: %q", errInvalidLogLevel, levelText)
	}

	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})), nil
}

func (report *migrationReport) writeJSONIfRequested(path string) error {
	if path == "" {
		return nil
	}

	if err := report.writeJSON(path); err != nil {
		return err
	}

	_, _ = fmt.Fprintln(os.Stdout, "report written to "+path)

	return nil
}
