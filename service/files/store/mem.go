package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/teapotovh/teapot/lib/fs"
	"github.com/teapotovh/teapot/lib/s3"
)

// NewMem creates an in-memory store.
func NewMem() (*Store, error) {
	return NewStore(newMemDB(0), newMemBlob())
}

type memState struct {
	revisions map[int64]uint64
	inodes    map[int64]map[uint64]Inode
}

type memDB struct {
	mu    sync.Mutex
	state *memState
	quota int64
}

func newMemDB(quota int64) *memDB {
	return &memDB{
		state: &memState{
			revisions: map[int64]uint64{},
			inodes:    map[int64]map[uint64]Inode{},
		},
		quota: quota,
	}
}

// Resolve implements DB.
func (d *memDB) Resolve(_ context.Context, uid int64, pth string) (Inode, error) {
	clean, err := fs.CleanPath(pth)
	if err != nil {
		return Inode{}, err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	return d.resolveLocked(uid, clean)
}

// List implements DB.
func (d *memDB) List(_ context.Context, uid int64, parentID uint64, after string, limit int) ([]Inode, error) {
	d.mu.Lock()

	inodes := make([]Inode, 0, limit)

	for _, inode := range d.state.inodes[uid] {
		if inode.Deleted || inode.ParentID != parentID || inode.Name <= after {
			continue
		}

		inodes = append(inodes, inode)
	}

	d.mu.Unlock()

	slices.SortFunc(inodes, func(a, b Inode) int {
		return strings.Compare(a.Name, b.Name)
	})

	if len(inodes) > limit {
		inodes = inodes[:limit]
	}

	return inodes, nil
}

// Put implements DB.
func (d *memDB) Put(_ context.Context, uid int64, pth, s3Key string, hash Hash, size int64) (*Inode, error) {
	parentPath, name, err := splitPath(pth)
	if err != nil {
		return nil, err
	}

	clean := path.Join(parentPath, name)

	d.mu.Lock()
	defer d.mu.Unlock()

	parent := syntheticRoot(uid)
	if parentPath != fs.PathSeparator {
		parent, err = d.resolveLocked(uid, parentPath)
		if err != nil {
			return nil, err
		}
	}

	if parent.Kind != KindDirectory {
		return nil, ErrNotDirectory
	}

	existing, err := d.resolveLocked(uid, clean)
	switch {
	case err == nil:
		if existing.Kind == KindDirectory {
			return nil, ErrIsDirectory
		}
	case errors.Is(err, ErrNotFound):
		existing = Inode{}
	default:
		return nil, err
	}

	if d.quota > 0 && d.usageLocked(uid, existing.NodeID)+size > d.quota {
		return nil, ErrQuotaExceeded
	}

	revision := d.allocateRevisionLocked(uid)

	nodeID := existing.NodeID
	if nodeID == 0 {
		nodeID = revision
	}

	inode := Inode{
		UID:      uid,
		NodeID:   nodeID,
		ParentID: parent.NodeID,
		Name:     name,
		Kind:     KindFile,
		Size:     size,
		ModTime:  time.Now().UTC(),
		Hash:     hash,
		S3Key:    s3Key,
		Revision: revision,
	}

	nodes := d.nodesLocked(uid)

	nodes[nodeID] = inode

	return &inode, nil
}

// Available implements DB.
func (d *memDB) Available(_ context.Context, uid int64, pth string) (int64, error) {
	if d.quota <= 0 {
		return math.MaxInt64, nil
	}

	clean, err := fs.CleanPath(pth)
	if err != nil {
		return 0, err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	existing, err := d.resolveLocked(uid, clean)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return 0, err
	}

	return max(d.quota-d.usageLocked(uid, existing.NodeID), 0), nil
}

// Mkdir implements DB.
func (d *memDB) Mkdir(_ context.Context, uid int64, pth string) error {
	clean, err := fs.CleanPath(pth)
	if err != nil {
		return err
	}

	if clean == fs.PathSeparator {
		return ErrInvalidPath
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	parent := syntheticRoot(uid)

	names := strings.Split(strings.TrimPrefix(clean, fs.PathSeparator), fs.PathSeparator)
	parentPath := fs.PathSeparator

	for i, rawName := range names {
		name, err := NormalizeName(rawName)
		if err != nil {
			return err
		}

		if parent.Kind != KindDirectory {
			return ErrNotDirectory
		}

		childPath := path.Join(parentPath, name)

		child, err := d.resolveLocked(uid, childPath)
		switch {
		case err == nil:
			if i == len(names)-1 {
				return ErrAlreadyExists
			}

			parent = child
		case errors.Is(err, ErrNotFound):
			revision := d.allocateRevisionLocked(uid)

			child = Inode{
				UID:      uid,
				NodeID:   revision,
				ParentID: parent.NodeID,
				Name:     name,
				Kind:     KindDirectory,
				ModTime:  time.Now().UTC(),
				Revision: revision,
			}

			d.nodesLocked(uid)[revision] = child
			parent = child
		default:
			return err
		}

		parentPath = childPath
	}

	return nil
}

// Delete implements DB.
func (d *memDB) Delete(_ context.Context, uid int64, pth string) error {
	clean, err := fs.CleanPath(pth)
	if err != nil {
		return err
	}

	if _, _, err := splitPath(clean); err != nil {
		return err
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	inode, err := d.resolveLocked(uid, clean)
	if err != nil {
		return err
	}

	if inode.Kind == KindDirectory {
		for _, child := range d.state.inodes[uid] {
			if !child.Deleted && child.ParentID == inode.NodeID {
				return ErrNotEmpty
			}
		}
	}

	d.allocateRevisionLocked(uid)

	delete(d.state.inodes[uid], inode.NodeID)

	return nil
}

// Rename implements DB.
func (d *memDB) Rename(_ context.Context, uid int64, oldPath, newPath string) error {
	oldParent, oldName, err := splitPath(oldPath)
	if err != nil {
		return err
	}

	newParentPath, newName, err := splitPath(newPath)
	if err != nil {
		return err
	}

	oldClean := path.Join(oldParent, oldName)
	newClean := path.Join(newParentPath, newName)

	d.mu.Lock()
	defer d.mu.Unlock()

	inode, err := d.resolveLocked(uid, oldClean)
	if err != nil {
		return err
	}

	parent := syntheticRoot(uid)
	if newParentPath != fs.PathSeparator {
		parent, err = d.resolveLocked(uid, newParentPath)
		if err != nil {
			return err
		}
	}

	if parent.Kind != KindDirectory {
		return ErrNotDirectory
	}

	if _, err := d.resolveLocked(uid, newClean); err == nil {
		return ErrAlreadyExists
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}

	if inode.Kind == KindDirectory &&
		(newClean == oldClean || strings.HasPrefix(newClean, oldClean+fs.PathSeparator)) {
		return ErrInvalidPath
	}

	inode.ParentID = parent.NodeID
	inode.Name = newName
	inode.ModTime = time.Now().UTC()
	inode.Revision = d.allocateRevisionLocked(uid)
	d.state.inodes[uid][inode.NodeID] = inode

	return nil
}

func (d *memDB) Close() {}

func (d *memDB) resolveLocked(uid int64, clean string) (Inode, error) {
	nodes := d.state.inodes[uid]
	root := syntheticRoot(uid)

	if clean == fs.PathSeparator {
		return root, nil
	}

	current := root

	for name := range strings.SplitSeq(strings.TrimPrefix(clean, fs.PathSeparator), fs.PathSeparator) {
		var found Inode

		ok := false

		for _, inode := range nodes {
			if inode.Deleted || inode.ParentID != current.NodeID || inode.Name != name {
				continue
			}

			found = inode
			ok = true

			break
		}

		if !ok {
			return Inode{}, ErrNotFound
		}

		current = found
	}

	return current, nil
}

func (d *memDB) usageLocked(uid int64, exclude uint64) int64 {
	var used int64

	for _, inode := range d.state.inodes[uid] {
		if inode.Deleted || inode.Kind != KindFile || inode.NodeID == exclude {
			continue
		}

		used += inode.Size
	}

	return used
}

func (d *memDB) allocateRevisionLocked(uid int64) uint64 {
	d.state.revisions[uid]++

	return d.state.revisions[uid]
}

func (d *memDB) nodesLocked(uid int64) map[uint64]Inode {
	nodes := d.state.inodes[uid]
	if nodes == nil {
		nodes = map[uint64]Inode{}
		d.state.inodes[uid] = nodes
	}

	return nodes
}

type memBlob struct {
	mu    sync.Mutex
	blobs map[string][]byte
}

func newMemBlob() *memBlob {
	return &memBlob{blobs: map[string][]byte{}}
}

func (b *memBlob) Put(_ context.Context, key string) (s3.Upload, error) {
	return &memWriter{blob: b, key: key}, nil
}

type memWriter struct {
	blob *memBlob
	key  string

	data   []byte
	hash   s3.Hash
	done   bool
	closed bool
}

// WriteAt implements s3.Upload.
func (w *memWriter) WriteAt(p []byte, off int64) (int, error) {
	if w.closed {
		return 0, fmt.Errorf("error while writing to closed upload: %w", os.ErrClosed)
	}

	if end := off + int64(len(p)); end > int64(len(w.data)) {
		data := make([]byte, end)
		copy(data, w.data)
		w.data = data
	}

	copy(w.data[off:], p)

	return len(p), nil
}

// Close implements s3.Upload.
func (w *memWriter) Close() error {
	if w.closed {
		return nil
	}

	w.closed = true
	w.hash = s3.HashBytes(w.data)
	w.done = true

	w.blob.mu.Lock()
	w.blob.blobs[w.key] = w.data
	w.blob.mu.Unlock()

	return nil
}

// Hash implements s3.Upload.
func (w *memWriter) Hash() (s3.Hash, bool) {
	return w.hash, w.done
}

// Abort implements s3.Upload.
func (w *memWriter) Abort() error {
	w.closed = true

	return nil
}

func (b *memBlob) Get(
	_ context.Context,
	key string,
	_ s3.Hash,
) (io.ReadSeekCloser, s3.Hash, error) {
	b.mu.Lock()
	data, ok := b.blobs[key]
	b.mu.Unlock()

	if !ok {
		return nil, s3.ZeroHash, os.ErrNotExist
	}

	return &readSeekCloser{Reader: bytes.NewReader(data)}, s3.HashBytes(data), nil
}

func (b *memBlob) Remove(_ context.Context, key string) error {
	b.mu.Lock()
	delete(b.blobs, key)
	b.mu.Unlock()

	return nil
}

type readSeekCloser struct {
	*bytes.Reader
}

func (r *readSeekCloser) Close() error { return nil }

// Ensure *memDB implements DB.
var _ DB = (*memDB)(nil)

// Ensure *memBlob implements Blob.
var _ Blob = (*memBlob)(nil)
