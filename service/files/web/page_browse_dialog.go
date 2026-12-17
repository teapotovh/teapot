package web

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"time"

	g "maragu.dev/gomponents"
	hx "maragu.dev/gomponents-htmx"
	hxhttp "maragu.dev/gomponents-htmx/http"
	h "maragu.dev/gomponents/html"

	"github.com/teapotovh/teapot/lib/ui"
	"github.com/teapotovh/teapot/lib/ui/components"
	"github.com/teapotovh/teapot/lib/webauth"
	"github.com/teapotovh/teapot/lib/webhandler"
	"github.com/teapotovh/teapot/lib/wideevent"
	"github.com/teapotovh/teapot/service/files"
	"github.com/teapotovh/teapot/service/files/store"
)

const (
	BrowseDialogNewFolder = "newfolder"
	BrowseDialogUpload    = "upload"
	BrowseDialogRename    = "rename"
	BrowseDialogDelete    = "delete"
)

var ErrInvalidBrowseDialog = errors.New("invalid browse dialog")

func (web *Web) BrowseDialog(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	dialog := r.PathValue("dialog")
	switch dialog {
	case BrowseDialogNewFolder:
		return web.BrowseDialogNewFolder(w, r)

	case BrowseDialogUpload:
		return web.BrowseDialogUpload(w, r)

	case BrowseDialogRename:
		return web.BrowseDialogRename(w, r)

	case BrowseDialogDelete:
		return web.BrowseDialogDelete(w, r)

	default:
		return nil, fmt.Errorf("could not serve requested dialog %q: %w", dialog, ErrInvalidBrowseDialog)
	}
}

// Extracts the base path for a dialog from the HX-Current-URL header
// and trims it down by removing the prefix.
func getDialogBasePath(r *http.Request, prefix string) (string, error) {
	curr := hxhttp.GetCurrentURL(r.Header)

	u, err := url.Parse(curr)
	if err != nil {
		return "", errors.Join(
			fmt.Errorf("could not parse current URL %q : %w", curr, err),
			webhandler.ErrBadRequest,
		)
	}

	dir, err := urlPath(prefix, u.Path)
	if err != nil {
		return "", fmt.Errorf("could not get relative path: %w", err)
	}

	return dir, nil
}

func (web *Web) BrowseDialogNewFolder(w http.ResponseWriter, r *http.Request) (result ui.Component, err error) {
	start := time.Now()
	defer func() { web.metrics.observeOperation(metricsOperationNewFolder, start, err) }()

	ctx, we, handle := wideevent.Start[NewFolderWideEvent](r.Context(), "NewFolder")
	defer func() { endEvent(handle, err) }()

	r = r.WithContext(ctx)

	auth := webauth.GetAuth(r)
	if auth == nil {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	we.User = auth.Username

	switch r.Method {
	case http.MethodGet:
		dir, err := getDialogBasePath(r, PathBrowse)
		if err != nil {
			return nil, err
		}

		we.Path = dir

		return newFolderDialog{
			url:  EscapePath(r.URL.Path),
			path: dir,
		}, nil

	case http.MethodPost:
		base := r.FormValue(dialogBaseID)

		rel := r.FormValue(newFolderDialogPathID)
		if base == "" || rel == "" {
			w.WriteHeader(http.StatusBadRequest)
			return dialogError{err: fmt.Errorf("invalid empty path: %w", webhandler.ErrBadRequest)}, nil
		}

		dir := path.Join(base, rel)
		we.Path = dir

		session, err := web.files.Session(ctx, auth.Username)
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}

		if err := session.FS().MkdirAll(ctx, storePath(dir)); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return dialogError{err: fmt.Errorf("error while creating folder %q: %w", dir, err)}, nil
		}

		return nil, webhandler.NewRedirectError(EscapePath(PathBrowseDirAt(dir)), http.StatusFound)
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

//nolint:gocyclo
func (web *Web) BrowseDialogUpload(w http.ResponseWriter, r *http.Request) (result ui.Component, err error) {
	start := time.Now()
	defer func() { web.metrics.observeOperation(metricsOperationUpload, start, err) }()

	ctx, we, handle := wideevent.Start[UploadWideEvent](r.Context(), "Upload")
	defer func() { endEvent(handle, err) }()

	r = r.WithContext(ctx)

	auth := webauth.GetAuth(r)
	if auth == nil {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	we.User = auth.Username

	switch r.Method {
	case http.MethodGet:
		dir, err := getDialogBasePath(r, PathBrowse)
		if err != nil {
			return nil, err
		}

		we.Base = dir

		return uploadDialog{
			url:  EscapePath(r.URL.Path),
			path: dir,
		}, nil

	case http.MethodPost:
		r.Body = http.MaxBytesReader(w, r.Body, files.MaxSize)

		reader, err := r.MultipartReader()
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return dialogError{err: fmt.Errorf("could not read multipart form: %w", err)}, nil
		}

		session, err := web.files.Session(ctx, auth.Username)
		if err != nil {
			return nil, webhandler.NewInternalError(err, nil)
		}

		var base string

		var uploaded bool

		for {
			part, err := reader.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}

			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return dialogError{err: fmt.Errorf("could not read multipart form: %w", err)}, nil
			}

			switch part.FormName() {
			case dialogBaseID:
				value, err := io.ReadAll(part)
				if err != nil {
					w.WriteHeader(http.StatusBadRequest)
					return dialogError{err: fmt.Errorf("could not read base path: %w", err)}, nil
				}

				base = string(value)
				we.Base = base

			case uploadDialogFileID:
				if base == "" || part.FileName() == "" {
					w.WriteHeader(http.StatusBadRequest)
					return dialogError{err: fmt.Errorf("invalid empty path/file: %w", webhandler.ErrBadRequest)}, nil
				}

				rel := path.Join(base, part.FileName())

				writer, writeErr := session.FS().Put(ctx, storePath(rel))
				if writeErr != nil {
					w.WriteHeader(http.StatusBadRequest)

					return dialogError{err: fmt.Errorf("error while writing file %q: %w", rel, writeErr)}, nil
				}

				var size int64

				if size, writeErr = io.Copy(writer, part); writeErr != nil {
					writeErr = errors.Join(writeErr, writer.Abort())

					w.WriteHeader(http.StatusBadRequest)

					return dialogError{err: fmt.Errorf("error while writing file %q: %w", rel, writeErr)}, nil
				}

				if writeErr = writer.Close(); writeErr != nil {
					if errors.Is(writeErr, store.ErrQuotaExceeded) {
						w.WriteHeader(http.StatusInsufficientStorage)

						return dialogError{err: store.ErrQuotaExceeded}, nil
					}

					w.WriteHeader(http.StatusBadRequest)

					return dialogError{err: fmt.Errorf("error while writing file %q: %w", rel, writeErr)}, nil
				}

				web.metrics.addUploadBytes(size)

				we.Files++
				we.Size += size

				uploaded = true
			}

			if err := part.Close(); err != nil {
				return nil, webhandler.NewInternalError(err, nil)
			}
		}

		if !uploaded {
			w.WriteHeader(http.StatusBadRequest)
			return dialogError{err: fmt.Errorf("invalid empty path/file: %w", webhandler.ErrBadRequest)}, nil
		}

		return nil, webhandler.NewRedirectError(EscapePath(PathBrowseDirAt(base)), http.StatusFound)
	}

	return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
}

func (web *Web) BrowseDialogRename(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	auth := webauth.GetAuth(r)
	if auth == nil {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
	}

	base, err := getDialogBasePath(r, PathBrowse)
	if err != nil {
		return nil, err
	}

	paths, err := selectedPaths(r)
	if err != nil {
		return nil, err
	}

	if len(paths) != 1 {
		return nil, fmt.Errorf("rename requires one entry: %w", webhandler.ErrBadRequest)
	}

	return renameDialog{
		url:  EscapePath(PathRenameAt(path.Join(base, paths[0]))),
		path: paths[0],
	}, nil
}

func (web *Web) BrowseDialogDelete(w http.ResponseWriter, r *http.Request) (ui.Component, error) {
	auth := webauth.GetAuth(r)
	if auth == nil {
		return nil, webhandler.NewRedirectError(PathIndex, http.StatusFound)
	}

	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		return nil, fmt.Errorf("invalid method %q: %w", r.Method, webhandler.ErrBadRequest)
	}

	path, err := getDialogBasePath(r, PathBrowse)
	if err != nil {
		return nil, err
	}

	paths, err := selectedPaths(r)
	if err != nil {
		return nil, err
	}

	return deleteDialog{
		url:   EscapePath(PathDeleteDirAt(path)),
		paths: paths,
	}, nil
}

const (
	newFolderDialogErrorContainerID = "newfolder-error"
	uploadDialogErrorContainerID    = "upload-error"
	dialogBaseID                    = "base"
	newFolderDialogPathID           = "path"
	uploadDialogFileID              = "file"
	renameDialogNameID              = "name"
)

var dialogStyle = ui.MustParseStyle(`
	& h3 {
		margin: 0 0 var(--size-3);
		padding-right: var(--size-9);
		font-size: var(--font-size-3);
		font-weight: var(--font-weight-6);
		line-height: var(--font-lineheight-2);
		max-inline-size: none;
	}

	& p {
		margin: 0 0 var(--size-2);
		line-height: var(--font-lineheight-4);
	}

	& ul {
		margin: 0 0 var(--size-2);
		padding-left: var(--size-5);
		line-height: var(--font-lineheight-4);
	}

	& form {
		margin-top: var(--size-4);
	}
`)

type newFolderDialog struct {
	url  string
	path string
}

var newFolderFormStyle = ui.MustParseStyle(`
	display: flex;
	flex-direction: column;
	gap: var(--size-3);

	& .hidden {
		display: none;
	}

	& .buttons {
		display: flex;
		justify-content: flex-end;
	}

	& .error {
		min-height: var(--size-7);
	}
`)

func (nfd newFolderDialog) Render(ctx ui.Context) g.Node {
	return h.Div(ctx.Class(dialogStyle),
		h.H3(g.Text("New Folder")),
		h.P(g.Text("Create a new folder in the current directory.")),
		h.P(
			g.Text("Adding folders recursively is also supported. Thus, creating a folder named "),
			components.Code(ctx, g.Text("documents/letters")),
			g.Text(" will create both the "), components.Code(ctx, g.Text("documents")),
			g.Text(" and "), components.Code(ctx, g.Text("documents/letters")), g.Text(" folders, as necessary."),
		),
		h.P(g.Text("Think of this as "), components.Code(ctx, g.Text("mkdir -p")), g.Text(".")),

		h.Form(
			ctx.Class(newFolderFormStyle),
			hx.Ext("response-targets"),
			hx.Post(nfd.url),
			hx.Swap("innerHTML"),
			g.Attr("hx-target-error", "#"+newFolderDialogErrorContainerID),

			h.Input(h.Class("hidden"),
				h.Type("text"),
				h.Name(dialogBaseID),
				h.ID(dialogBaseID),
				h.Value(nfd.path),
			),
			components.Input(ctx, newFolderDialogPathID, "text", "Path"),

			h.Div(h.Class("buttons"),
				components.Button(ctx, h.Type("submit"), g.Text("Create")),
			),

			h.Div(h.ID(newFolderDialogErrorContainerID), h.Class("error")),
		),
	)
}

type uploadDialog struct {
	url  string
	path string
}

var uploadFormStyle = ui.MustParseStyle(`
	display: flex;
	flex-direction: column;
	gap: var(--size-3);

	& .hidden {
		display: none;
	}

	& .input {
		display: flex;
		align-items: center;
		gap: var(--size-2);
	}

	& .input > div {
		flex: 1;
		min-width: 0;
	}

	& .error {
		min-height: var(--size-7);
	}

	@media (max-width: 480px) {
		& .input {
			flex-direction: column;
			align-items: stretch;
		}
	}
`)

func (ud uploadDialog) Render(ctx ui.Context) g.Node {
	cd := path.Base(ud.path)
	exampleFile := "main.cpp"

	return h.Div(
		ctx.Class(dialogStyle),
		h.H3(g.Text("Upload")),
		h.P(g.Text("Upload files in the current directory.")),
		h.P(
			g.Text("Each file will maintain the same name it has when you upload it. "),
			g.Text("For example, if you upload a file called "),
			components.Code(ctx, g.Text(exampleFile)),
			g.Text(" it will be placed in the current folder ("), components.Code(ctx, g.Text(cd)),
			g.Text(") as "), components.Code(ctx, g.Text(exampleFile)), g.Text("."),
		),
		h.P(
			g.Text(
				"Placing files under subfolders is not supported, although you could get it to work with some trickery ;).",
			),
		),

		h.Form(
			ctx.Class(uploadFormStyle),
			hx.Ext("response-targets"),
			hx.Encoding("multipart/form-data"),
			hx.Post(ud.url),
			hx.Swap("innerHTML"),
			g.Attr("hx-target-error", "#"+uploadDialogErrorContainerID),

			h.Input(h.Class("hidden"),
				h.Type("text"),
				h.Name(dialogBaseID),
				h.ID(dialogBaseID),
				h.Value(ud.path),
			),

			h.Div(h.Class("input"),
				components.FileInput(
					ctx,
					uploadDialogFileID,
					"Select files",
					h.Multiple(),
					g.Attr(
						"onchange",
						"document.querySelector('label[for="+uploadDialogFileID+"]').textContent = this.files.length > 1 ? `${this.files.length} files selected` : this.files[0]?.name || 'Select files'",
					),
				),
				components.Button(ctx, h.Type("submit"), g.Text("Upload")),
			),

			h.Div(h.ID(uploadDialogErrorContainerID), h.Class("error")),
		),
	)
}

type renameDialog struct {
	url  string
	path string
}

func (rd renameDialog) Render(ctx ui.Context) g.Node {
	name := path.Base(rd.path)

	return h.Div(ctx.Class(dialogStyle),
		h.H3(g.Text("Rename")),
		h.P(g.Text("Rename the selected entry.")),
		h.P(components.Code(ctx, g.Text(name))),

		h.Form(
			ctx.Class(newFolderFormStyle),
			hx.Ext("response-targets"),
			hx.Post(rd.url),
			hx.Swap("innerHTML"),
			g.Attr("hx-target-error", "#"+newFolderDialogErrorContainerID),

			components.ValueInput(ctx, renameDialogNameID, "text", "Name", name, true),

			h.Div(h.Class("buttons"),
				components.Button(ctx, h.Type("submit"), g.Text("Rename")),
			),

			h.Div(h.ID(newFolderDialogErrorContainerID), h.Class("error")),
		),
	)
}

type deleteDialog struct {
	url   string
	paths []string
}

func (dd deleteDialog) Render(ctx ui.Context) g.Node {
	return h.Div(ctx.Class(dialogStyle),
		h.H3(g.Text("Delete")),
		h.P(g.Text("Delete the selected entries? This cannot be undone.")),
		h.Ul(
			g.Map(dd.paths, func(filePath string) g.Node {
				return h.Li(components.Code(ctx, g.Text(path.Base(filePath))))
			}),
		),

		h.Form(
			ctx.Class(newFolderFormStyle),
			hx.Ext("response-targets"),
			hx.Post(dd.url),
			hx.Swap("innerHTML"),
			g.Attr("hx-target-error", "#"+newFolderDialogErrorContainerID),

			g.Map(dd.paths, func(path string) g.Node {
				return h.Input(
					h.Type("hidden"),
					h.Name(selectionPathID),
					h.Value(path),
				)
			}),

			h.Div(h.Class("buttons"),
				components.DangerButton(ctx, h.Type("submit"), g.Text("Delete")),
			),

			h.Div(h.ID(newFolderDialogErrorContainerID), h.Class("error")),
		),
	)
}

type dialogError struct {
	err error
}

func (de dialogError) Render(ctx ui.Context) g.Node {
	return components.ErrorNotification(ctx, de.err)
}
