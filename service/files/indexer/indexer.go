package indexer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path"
	"strings"
	"time"

	"github.com/teapotovh/teapot/lib/embed"
	"github.com/teapotovh/teapot/lib/extracttext"
	"github.com/teapotovh/teapot/lib/ldap"
	ldapusers "github.com/teapotovh/teapot/lib/ldap/users"
	"github.com/teapotovh/teapot/lib/remotefiles"
	"github.com/teapotovh/teapot/lib/run"
	"github.com/teapotovh/teapot/lib/s3"
	"github.com/teapotovh/teapot/lib/search"
)

const (
	// DefaultMaxFileSize is the default maximum size in bytes of a file to index.
	DefaultMaxFileSize int64 = 4 << 20

	// rootPath is the root of every user tree.
	rootPath = "/"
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
func (i *Indexer) Run(step run.Step) (err error) {
	defer func() {
		if err != nil {
			i.metrics.incErrors()
		}
	}()

	step.Add("ldap", i.users)
	step.Add("files", i.files)
	step.Add("embed", i.embedder)
	step.Add("index", i.index)

	step.Wait()
	step.Notify()

	return i.indexAll(step.Context())
}

func (i *Indexer) indexAll(ctx context.Context) error {
	users, err := i.users.List(ctx)
	if err != nil {
		return fmt.Errorf("error while listing users: %w", err)
	}

	documents := 0

	for _, user := range users {
		if err := i.walk(ctx, int64(user.UID), rootPath, &documents); err != nil {
			return err
		}
	}

	i.logger.InfoContext(ctx, "files indexing finished", "users", len(users), "documents", documents)

	return nil
}

func (i *Indexer) walk(ctx context.Context, uid int64, dir string, documents *int) error {
	fs := i.files.For(uid)

	var cursor *remotefiles.Cursor

	for {
		page, err := fs.List(ctx, dir, cursor)
		if err != nil {
			return fmt.Errorf("error while listing %q: %w", dir, err)
		}

		for _, inode := range page.Inodes {
			nodePath := path.Join(dir, inode.Name)

			if inode.Kind == remotefiles.KindDirectory {
				if err := i.walk(ctx, uid, nodePath, documents); err != nil {
					return err
				}

				continue
			}

			if err := i.indexFile(ctx, uid, inode, nodePath); err != nil {
				return err
			}

			*documents++
		}

		if page.Cursor == nil {
			return nil
		}

		cursor = page.Cursor
	}
}

func (i *Indexer) indexFile(
	ctx context.Context,
	uid int64,
	inode remotefiles.Inode,
	nodePath string,
) error {
	identifier := search.Identifier{Service: search.ServiceFiles, ID: inode.S3Key}

	document, err := newDocument(uid, inode, nodePath)
	if err != nil {
		return err
	}

	version, err := i.index.Version(ctx, identifier)
	switch {
	case err == nil && version == document.Version:
		return nil
	case err != nil && !errors.Is(err, search.ErrNotFound):
		return fmt.Errorf("error while reading document version for %q: %w", identifier.ID, err)
	}

	return i.indexDocument(ctx, identifier, document, inode)
}

func (i *Indexer) indexDocument(
	ctx context.Context,
	identifier search.Identifier,
	document search.Document,
	inode remotefiles.Inode,
) error {
	if inode.Size > i.maxFileSize {
		return i.putDocument(ctx, identifier, document, nil)
	}

	reader, etag, err := i.blobs.Get(ctx, inode.S3Key, s3.ZeroHash)
	if err != nil {
		return fmt.Errorf("error while reading the blob for %q: %w", identifier.ID, err)
	}

	data, readErr := io.ReadAll(io.LimitReader(reader, i.maxFileSize+1))
	closeErr := reader.Close()

	if readErr != nil || closeErr != nil {
		return fmt.Errorf(
			"error while reading the blob for %q: %w",
			identifier.ID,
			errors.Join(readErr, closeErr),
		)
	}

	document.Version = string(etag)

	if int64(len(data)) > i.maxFileSize {
		return i.putDocument(ctx, identifier, document, nil)
	}

	passages, err := i.extractor.Extract(bytes.NewReader(data))
	if errors.Is(err, extracttext.ErrUnsupported) {
		return i.putDocument(ctx, identifier, document, nil)
	}

	if err != nil {
		return fmt.Errorf("error while extracting text for %q: %w", identifier.ID, err)
	}

	chunks := make([]search.Chunk, 0)
	ordinal := 0

	for passageIndex, passage := range passages {
		embeddings, err := i.embedder.EmbedPassage(ctx, passage.Text)
		if err != nil {
			return fmt.Errorf("error while embedding %q: %w", identifier.ID, err)
		}

		offset := 0

		for _, embedding := range embeddings {
			position, err := chunkPosition(passageIndex, passage, embedding.Text, &offset)
			if err != nil {
				return fmt.Errorf("error while encoding chunk position for %q: %w", identifier.ID, err)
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

	return i.putDocument(ctx, identifier, document, chunks)
}

func (i *Indexer) putDocument(
	ctx context.Context,
	identifier search.Identifier,
	document search.Document,
	chunks []search.Chunk,
) error {
	if err := i.index.Put(ctx, identifier, document, chunks); err != nil {
		return fmt.Errorf("error while writing document %q: %w", identifier.ID, err)
	}

	if len(chunks) == 0 {
		i.metrics.incSkipped()
	} else {
		i.metrics.incIndexed()
	}

	return nil
}

func newDocument(uid int64, inode remotefiles.Inode, nodePath string) (search.Document, error) {
	properties, err := json.Marshal(documentProperties{
		UID:        uid,
		NodeID:     inode.NodeID,
		Path:       nodePath,
		Size:       inode.Size,
		ModifiedAt: inode.ModTime,
	})
	if err != nil {
		return search.Document{}, fmt.Errorf("error while encoding document properties: %w", err)
	}

	ref, err := json.Marshal(documentRef{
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

type chunkRect struct {
	XMin float64 `json:"xMin"`
	YMin float64 `json:"yMin"`
	XMax float64 `json:"xMax"`
	YMax float64 `json:"yMax"`
}

type chunkRange struct {
	Passage int        `json:"passage"`
	Start   int        `json:"start"`
	End     int        `json:"end"`
	Page    int        `json:"page,omitempty"`
	Rect    *chunkRect `json:"rect,omitempty"`
}

func chunkPosition(
	passageIndex int,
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

	position := chunkRange{
		Passage: passageIndex,
		Start:   start,
		End:     end,
		Page:    passage.Page,
	}

	if passage.Page > 0 {
		position.Rect = &chunkRect{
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

type documentProperties struct {
	UID        int64     `json:"uid"`
	NodeID     uint64    `json:"nodeId"`
	Path       string    `json:"path"`
	Size       int64     `json:"size"`
	ModifiedAt time.Time `json:"modifiedAt"`
}

type documentRef struct {
	UID    int64  `json:"uid"`
	NodeID uint64 `json:"nodeId"`
	Path   string `json:"path"`
}

// Ensure the indexer implements run.Runnable.
var _ run.Runnable = (*Indexer)(nil)
