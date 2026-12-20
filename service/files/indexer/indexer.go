package indexer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/gammazero/workerpool"

	"github.com/teapotovh/teapot/lib/embed"
	"github.com/teapotovh/teapot/lib/extracttext"
	"github.com/teapotovh/teapot/lib/ldap"
	ldapusers "github.com/teapotovh/teapot/lib/ldap/users"
	"github.com/teapotovh/teapot/lib/remotefiles"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/lib/search"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/files"
)

const (
	// DefaultMaxFileSize is the default maximum size in bytes of a file to index.
	DefaultMaxFileSize int64 = 4 << 20

	// rootPath is the root of every user tree.
	rootPath = "/"

	// MaxParallel is the maximum number of users and files processed at once.
	MaxParallel = 8

	metricsScrapeDelay = time.Minute
)

var (
	// ErrInvalidConfig reports a non-positive max file size.
	ErrInvalidConfig = errors.New("invalid config")

	emptyJSON = json.RawMessage("{}")
)

// Config configures the indexer.
type Config struct {
	// LDAP is the LDAP configuration.
	LDAP ldap.LDAPConfig
	// Files is the files service configuration.
	Files remotefiles.Config
	// S3 is the S3 blob store configuration.
	S3 s3.Config
	// Embed is the embed client configuration.
	Embed embed.Config
	// Index is the search index client configuration.
	Index search.Config
	// MaxFileSize is the maximum size in bytes of a file to index.
	MaxFileSize int64
}

// Indexer walks the user trees and stores their text in the search index.
type Indexer struct {
	logger *slog.Logger

	users     *ldapusers.Direct
	files     *remotefiles.RemoteFiles
	blobs     *s3.Direct
	embedder  *embed.Client
	index     *search.Indexer
	extractor *extracttext.ExtractText

	maxFileSize int64

	metrics metrics
}

// NewIndexer creates an indexer.
func NewIndexer(config Config, logger *slog.Logger) (*Indexer, error) {
	if config.MaxFileSize <= 0 {
		return nil, ErrInvalidConfig
	}

	factory, err := ldap.NewFactory(config.LDAP, logger.With("component", "ldap"))
	if err != nil {
		return nil, fmt.Errorf("error while building the LDAP factory: %w", err)
	}

	blobs, err := s3.NewDirect(config.S3)
	if err != nil {
		return nil, fmt.Errorf("error while creating the direct S3 reader: %w", err)
	}

	files, err := remotefiles.NewRemoteFiles(
		config.Files,
		blobs,
		logger.With("component", "remotefiles"),
	)
	if err != nil {
		return nil, fmt.Errorf("error while creating the remote files client: %w", err)
	}

	embedder, err := embed.NewClient(config.Embed)
	if err != nil {
		return nil, fmt.Errorf("error while creating the embed client: %w", err)
	}

	idx, err := search.NewIndexer(config.Index, logger.With("component", "index"))
	if err != nil {
		return nil, fmt.Errorf("error while creating the index client: %w", err)
	}

	indexer := &Indexer{
		logger: logger,

		users:     ldapusers.NewDirect(factory),
		files:     files,
		blobs:     blobs,
		embedder:  embedder,
		index:     idx,
		extractor: extracttext.NewExtractText(),

		maxFileSize: config.MaxFileSize,
	}

	indexer.metrics.initMetrics()

	return indexer, nil
}

// Run implements run.Runnable.
func (i *Indexer) Run(step run.Step) error {
	step.Add("ldap", i.users)
	step.Add("files", i.files)
	step.Add("embed", i.embedder)
	step.Add("index", i.index)

	step.Wait()
	step.Notify()

	err := i.indexAll(step.Context())

	time.Sleep(metricsScrapeDelay)

	return err
}

func (i *Indexer) indexAll(ctx context.Context) error {
	ctx = wideevent.WithLogger(ctx, i.logger)

	users, err := i.users.List(ctx)
	if err != nil {
		i.metrics.incErrors()

		return fmt.Errorf("error while listing users: %w", err)
	}

	e := &explorer{
		indexer: i,
		explore: workerpool.New(MaxParallel),
		index:   workerpool.New(MaxParallel),
		tally:   &tally{},
	}

	for _, user := range users {
		e.submit(ctx, int64(user.UID), rootPath)
	}

	e.wg.Wait()
	e.explore.StopWait()
	e.index.StopWait()

	i.logger.InfoContext(ctx, "files indexing finished", "users", len(users), "documents", e.tally.successes())

	return e.tally.join()
}

type explorer struct {
	indexer *Indexer
	explore *workerpool.WorkerPool
	index   *workerpool.WorkerPool
	tally   *tally
	wg      sync.WaitGroup
}

func (e *explorer) submit(ctx context.Context, uid int64, dir string) {
	e.wg.Add(1)

	e.explore.Submit(func() {
		defer e.wg.Done()

		e.walk(ctx, uid, dir)
	})
}

func (e *explorer) walk(ctx context.Context, uid int64, dir string) {
	fs := e.indexer.files.For(uid)

	var cursor *remotefiles.Cursor

	for {
		page, err := fs.List(ctx, dir, cursor)
		if err != nil {
			e.indexer.metrics.incErrors()
			e.tally.add(fmt.Errorf("error while listing %q: %w", dir, err))

			return
		}

		for _, inode := range page.Inodes {
			nodePath := path.Join(dir, inode.Name)

			if inode.Kind == remotefiles.KindDirectory {
				e.submit(ctx, uid, nodePath)

				continue
			}

			e.index.Submit(func() {
				e.tally.add(e.indexer.indexFile(ctx, uid, inode, nodePath))
			})
		}

		if page.Cursor == nil {
			return
		}

		cursor = page.Cursor
	}
}

func (i *Indexer) indexFile(
	ctx context.Context,
	uid int64,
	inode remotefiles.Inode,
	nodePath string,
) (err error) {
	ctx, we, handle := wideevent.Start[indexFileWideEvent](ctx, "IndexFile")
	defer func() {
		i.metrics.observe(err, we.Outcome)

		handle.End(err)
	}()

	we.Path = nodePath
	we.S3Key = inode.S3Key
	we.Size = inode.Size

	identifier := search.Identifier{Service: search.ServiceFiles, ID: inode.S3Key}

	document, err := newDocument(uid, inode, nodePath)
	if err != nil {
		return err
	}

	version, err := i.index.Version(ctx, identifier)
	switch {
	case err == nil && version == document.Version:
		we.Outcome = OutcomeSkipped

		return nil
	case err != nil && !errors.Is(err, search.ErrNotFound):
		return fmt.Errorf("error while reading document version for %q: %w", identifier.ID, err)
	}

	if inode.Size > i.maxFileSize {
		we.Outcome = OutcomeSkipped

		return nil
	}

	reader, etag, err := i.blobs.Get(ctx, inode.S3Key, s3.ZeroHash)
	if err != nil {
		return fmt.Errorf("error while reading the blob for %q: %w", identifier.ID, err)
	}

	document.Version = string(etag)

	passages, extractErr := i.extractor.Extract(reader)

	closeErr := reader.Close()
	if closeErr != nil {
		return fmt.Errorf("error while closing the blob for %q: %w", identifier.ID, closeErr)
	}

	if errors.Is(extractErr, extracttext.ErrUnsupported) {
		we.Outcome = OutcomeSkipped

		return nil
	}

	if extractErr != nil {
		return fmt.Errorf("error while extracting text for %q: %w", identifier.ID, extractErr)
	}

	we.Passages = len(passages)

	chunks, err := i.buildChunks(ctx, identifier, passages)
	if err != nil {
		return err
	}

	we.Chunks = len(chunks)

	if err := i.index.Put(ctx, identifier, document, chunks); err != nil {
		return fmt.Errorf("error while writing document %q: %w", identifier.ID, err)
	}

	we.Outcome = OutcomeSuccess
	if len(chunks) == 0 {
		we.Outcome = OutcomeSkipped
	}

	return nil
}

func (i *Indexer) buildChunks(
	ctx context.Context,
	identifier search.Identifier,
	passages []extracttext.Passage,
) ([]search.Chunk, error) {
	chunks := make([]search.Chunk, 0)
	ordinal := 0

	for _, passage := range passages {
		embeddings, err := i.embedder.EmbedPassage(ctx, passage.Text)
		if err != nil {
			return nil, fmt.Errorf("error while embedding %q: %w", identifier.ID, err)
		}

		offset := 0

		for _, embedding := range embeddings {
			position, err := chunkPosition(passage, embedding.Text, &offset)
			if err != nil {
				return nil, fmt.Errorf("error while encoding chunk position for %q: %w", identifier.ID, err)
			}

			chunks = append(chunks, search.Chunk{
				Ordinal:   ordinal,
				Text:      embedding.Text,
				Embedding: embedding.Vector,
				Position:  position,
			})
			ordinal++
		}
	}

	return chunks, nil
}

func newDocument(uid int64, inode remotefiles.Inode, nodePath string) (search.Document, error) {
	properties, err := json.Marshal(files.DocumentProperties{UID: uid})
	if err != nil {
		return search.Document{}, fmt.Errorf("error while encoding document properties: %w", err)
	}

	ref, err := json.Marshal(files.DocumentRef{
		UID:    uid,
		NodeID: inode.NodeID,
		Path:   nodePath,
	})
	if err != nil {
		return search.Document{}, fmt.Errorf("error while encoding document ref: %w", err)
	}

	return search.Document{
		Version:    string(inode.Hash),
		Properties: properties,
		Ref:        ref,
	}, nil
}

func chunkPosition(
	passage extracttext.Passage,
	chunk string,
	offset *int,
) (json.RawMessage, error) {
	if chunk == "" {
		return emptyJSON, nil
	}

	index := strings.Index(passage.Text[*offset:], chunk)
	if index < 0 {
		return emptyJSON, nil
	}

	start := *offset + index
	end := start + len(chunk)
	*offset = start

	position := files.ChunkRange{}

	if sourceStart, sourceEnd, ok := passage.SourceRange(start, end); ok {
		position.Start = &sourceStart
		position.End = &sourceEnd
	}

	if passage.Page > 0 {
		position.Page = passage.Page
		position.Rect = &files.ChunkRect{
			XMin: passage.Rect.XMin,
			YMin: passage.Rect.YMin,
			XMax: passage.Rect.XMax,
			YMax: passage.Rect.YMax,
		}
	}

	raw, err := json.Marshal(position)
	if err != nil {
		return nil, fmt.Errorf("error while encoding chunk position: %w", err)
	}

	return raw, nil
}

// Ensure the indexer implements run.Runnable.
var _ run.Runnable = (*Indexer)(nil)
