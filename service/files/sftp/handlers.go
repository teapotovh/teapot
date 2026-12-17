package sftp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"sync"
	"time"

	sftplib "github.com/pkg/sftp"

	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/files/store"
)

const (
	fileMode      = 0o644
	directoryMode = 0o755

	requestMethodList        = "List"
	requestMethodStat        = "Stat"
	requestMethodLstat       = "Lstat"
	requestMethodMkdir       = "Mkdir"
	requestMethodRmdir       = "Rmdir"
	requestMethodRemove      = "Remove"
	requestMethodRename      = "Rename"
	requestMethodPosixRename = "PosixRename"
	requestMethodSetstat     = "Setstat"
)

type handler struct {
	ctx context.Context

	fs *store.FS

	metrics *metrics
}

// Fileread implements sftp.FileReader.
func (h *handler) Fileread(request *sftplib.Request) (_ io.ReaderAt, err error) {
	ctx, we, handle := wideevent.Start[ReadWideEvent](h.ctx, "Fileread")
	defer func() { handle.End(err) }()

	we.Method = request.Method
	we.Path = request.Filepath

	start := time.Now()
	defer func() { h.metrics.observeOperation(request.Method, start, err) }()

	file, err := h.fs.Open(ctx, request.Filepath)
	if err != nil {
		return nil, storeError(err)
	}

	return &readerAt{file: file}, nil
}

// Filewrite implements sftp.FileWriter.
func (h *handler) Filewrite(request *sftplib.Request) (_ io.WriterAt, err error) {
	start := time.Now()
	defer func() { h.metrics.observeOperation(request.Method, start, err) }()

	writer, err := h.fs.Put(h.ctx, request.Filepath)
	if err != nil {
		return nil, storeError(err)
	}

	return writer, nil
}

// Filecmd implements sftp.FileCmder.
func (h *handler) Filecmd(request *sftplib.Request) (err error) {
	ctx, we, handle := wideevent.Start[CmdWideEvent](h.ctx, "Filecmd")
	defer func() { handle.End(err) }()

	we.Method = request.Method
	we.Path = request.Filepath
	we.Target = request.Target

	start := time.Now()
	defer func() { h.metrics.observeOperation(request.Method, start, err) }()

	switch request.Method {
	case requestMethodMkdir:
		return storeError(h.fs.MkdirAll(ctx, request.Filepath))
	case requestMethodRemove, requestMethodRmdir:
		return storeError(h.fs.Delete(ctx, request.Filepath))
	case requestMethodRename, requestMethodPosixRename:
		if _, statErr := h.fs.Stat(ctx, request.Target); statErr == nil {
			if err := h.fs.Delete(ctx, request.Target); err != nil {
				return storeError(err)
			}
		} else if !errors.Is(statErr, store.ErrNotFound) {
			return storeError(statErr)
		}

		return storeError(h.fs.Rename(ctx, request.Filepath, request.Target))
	case requestMethodSetstat:
		// The store does not keep permissions or timestamps.
		return nil
	default:
		return sftplib.ErrSSHFxOpUnsupported
	}
}

// Filelist implements sftp.FileLister.
func (h *handler) Filelist(request *sftplib.Request) (_ sftplib.ListerAt, err error) {
	ctx, we, handle := wideevent.Start[ListWideEvent](h.ctx, "Filelist")
	defer func() { handle.End(err) }()

	we.Method = request.Method
	we.Path = request.Filepath

	start := time.Now()
	defer func() { h.metrics.observeOperation(request.Method, start, err) }()

	switch request.Method {
	case requestMethodList:
		infos, err := h.list(ctx, request.Filepath)
		if err != nil {
			return nil, err
		}

		we.Entries = len(infos)

		return listerAt(infos), nil
	case requestMethodStat, requestMethodLstat:
		inode, err := h.fs.Stat(ctx, request.Filepath)
		if err != nil {
			return nil, storeError(err)
		}

		return listerAt{newFileInfo(inode, request.Filepath)}, nil
	default:
		return nil, sftplib.ErrSSHFxOpUnsupported
	}
}

func (h *handler) list(ctx context.Context, name string) ([]os.FileInfo, error) {
	infos := []os.FileInfo{}

	var cursor *store.Cursor

	for {
		page, err := h.fs.List(ctx, name, cursor)
		if err != nil {
			return nil, storeError(err)
		}

		for _, inode := range page.Inodes {
			infos = append(infos, newFileInfo(inode, path.Join(name, inode.Name)))
		}

		if page.Cursor == nil {
			return infos, nil
		}

		cursor = page.Cursor
	}
}

// readerAt adapts a seekable file to io.ReaderAt.
type readerAt struct {
	mu     sync.Mutex
	file   store.File
	offset int64
}

// ReadAt implements io.ReaderAt.
func (r *readerAt) ReadAt(p []byte, off int64) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.offset != off {
		if _, err := r.file.Seek(off, io.SeekStart); err != nil {
			return 0, err
		}

		r.offset = off
	}

	n, err := r.file.Read(p)
	r.offset += int64(n)

	return n, err
}

// Close implements io.Closer.
func (r *readerAt) Close() error {
	return r.file.Close()
}

// listerAt implements sftp.ListerAt.
type listerAt []os.FileInfo

// ListAt implements sftp.ListerAt.
func (l listerAt) ListAt(infos []os.FileInfo, offset int64) (int, error) {
	if offset >= int64(len(l)) {
		return 0, io.EOF
	}

	n := copy(infos, l[offset:])
	if n < len(infos) {
		return n, io.EOF
	}

	return n, nil
}

// fileInfo implements os.FileInfo.
type fileInfo struct {
	inode store.Inode
	name  string
}

func newFileInfo(inode store.Inode, name string) fileInfo {
	return fileInfo{inode: inode, name: name}
}

// Name implements os.FileInfo.
func (f fileInfo) Name() string {
	return path.Base(f.name)
}

// Size implements os.FileInfo.
func (f fileInfo) Size() int64 {
	return f.inode.Size
}

// Mode implements os.FileInfo.
func (f fileInfo) Mode() os.FileMode {
	if f.inode.Kind == store.KindDirectory {
		return os.ModeDir | directoryMode
	}

	return fileMode
}

// ModTime implements os.FileInfo.
func (f fileInfo) ModTime() time.Time {
	return f.inode.ModTime
}

// IsDir implements os.FileInfo.
func (f fileInfo) IsDir() bool {
	return f.inode.Kind == store.KindDirectory
}

// Sys implements os.FileInfo.
func (f fileInfo) Sys() any {
	return nil
}

func storeError(err error) error {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrParentNotFound):
		return sftplib.ErrSSHFxNoSuchFile
	case errors.Is(err, store.ErrAlreadyExists),
		errors.Is(err, store.ErrNotEmpty),
		errors.Is(err, store.ErrNotDirectory),
		errors.Is(err, store.ErrIsDirectory),
		errors.Is(err, store.ErrInvalidPath),
		errors.Is(err, store.ErrInvalidName),
		errors.Is(err, store.ErrQuotaExceeded):
		return fmt.Errorf("%w: %w", sftplib.ErrSSHFxFailure, err)
	default:
		return err
	}
}

// Ensure handler implements the SFTP handler interfaces.
var (
	_ sftplib.FileReader = (*handler)(nil)
	_ sftplib.FileWriter = (*handler)(nil)
	_ sftplib.FileCmder  = (*handler)(nil)
	_ sftplib.FileLister = (*handler)(nil)
)
