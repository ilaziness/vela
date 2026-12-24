package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"

	"github.com/go-gui-org/go-edit/edit/buffer"
	"github.com/go-gui-org/go-edit/edit/highlight"
	"github.com/go-gui-org/go-gui/gui"
	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/applog"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/sftp"
	"github.com/ilaziness/vela/ui/errtext"
)

// SFTPViewerState is the window-wide read-only remote file viewer modal.
type SFTPViewerState struct {
	SessionID   string
	Path        string
	Name        string
	Loading     bool
	EditorID    string
	Buffer      *buffer.Buffer
	Decorations []buffer.DecorationProvider
}

// viewableTextExts lists the text and source suffixes the viewer accepts.
var viewableTextExts = map[string]bool{
	".txt": true, ".text": true, ".log": true, ".md": true, ".markdown": true,
	".rst": true, ".adoc": true, ".json": true, ".jsonc": true, ".json5": true,
	".yaml": true, ".yml": true, ".toml": true, ".ini": true, ".cfg": true,
	".conf": true, ".env": true, ".properties": true, ".xml": true, ".plist": true,
	".csv": true, ".tsv": true, ".diff": true, ".patch": true,
	".html": true, ".htm": true, ".css": true, ".scss": true, ".sass": true,
	".less": true, ".vue": true, ".svelte": true, ".js": true, ".mjs": true,
	".cjs": true, ".jsx": true, ".ts": true, ".tsx": true, ".sh": true,
	".bash": true, ".zsh": true, ".fish": true, ".bat": true, ".cmd": true,
	".ps1": true, ".lua": true, ".pl": true, ".pm": true, ".r": true,
	".go": true, ".py": true, ".rb": true, ".php": true, ".java": true,
	".kt": true, ".kts": true, ".scala": true, ".groovy": true, ".c": true,
	".h": true, ".cc": true, ".cpp": true, ".cxx": true, ".hpp": true,
	".hh": true, ".cs": true, ".rs": true, ".swift": true, ".m": true,
	".mm": true, ".dart": true, ".sql": true, ".graphql": true, ".gql": true,
	".proto": true, ".thrift": true, ".asm": true, ".s": true, ".tex": true,
	".bib": true, ".tpl": true, ".tmpl": true,
	".bashrc": true, ".zshrc": true, ".vimrc": true, ".editorconfig": true,
	".gitignore": true, ".gitattributes": true, ".dockerignore": true, ".npmrc": true,
}

// IsViewableTextName reports whether name has a supported text suffix.
func IsViewableTextName(name string) bool {
	return viewableTextExts[strings.ToLower(path.Ext(name))]
}

// SFTPCanViewFile reports whether a remote file is eligible for the viewer.
func SFTPCanViewFile(fi sftp.FileInfo) bool {
	return !fi.IsDir && fi.Size <= sftp.MaxTextViewBytes && IsViewableTextName(fi.Name)
}

// SFTPViewRemote downloads a remote text file into memory and opens the
// read-only viewer modal. The modal appears immediately with a loading state.
func (c *Controller) SFTPViewRemote(w *gui.Window, sessID, remotePath string) {
	if w == nil || sessID == "" {
		return
	}
	remotePath = path.Clean(remotePath)
	base := path.Base(remotePath)
	if remotePath == "." || !IsViewableTextName(base) {
		return
	}
	mgr := c.SFTPManager()
	if mgr == nil {
		c.toast(gui.ToastError, "", i18n.Tf("sftp.view_failed", base, i18n.T("sftp.unsupported")))
		return
	}

	st := gui.State[State](w)
	st.SFTPViewerSeq++
	v := &SFTPViewerState{
		SessionID: sessID,
		Path:      remotePath,
		Name:      base,
		Loading:   true,
		EditorID:  fmt.Sprintf("sftp-viewer-editor-%d", st.SFTPViewerSeq),
	}
	st.SFTPViewer = v
	w.SetFocus("sftp-viewer")
	w.InvalidateLayout()
	w.InvalidateRender()

	go func() {
		var buf *buffer.Buffer
		var decos []buffer.DecorationProvider
		data, err := mgr.ReadFileBytes(sessID, remotePath, sftp.MaxTextViewBytes)
		if err == nil {
			buf, err = buffer.Load(bytes.NewReader(data))
		}
		if err == nil {
			buf.Props.FilePath = remotePath
			if hl := highlight.New(buf, "", nil); hl != nil {
				decos = []buffer.DecorationProvider{hl}
			}
		}
		w.QueueCommand(func(win *gui.Window) {
			c.finishSFTPViewerLoad(win, v, buf, decos, err)
		})
	}()
}

// finishSFTPViewerLoad applies an async load result on the UI thread.
func (c *Controller) finishSFTPViewerLoad(win *gui.Window, v *SFTPViewerState, buf *buffer.Buffer, decos []buffer.DecorationProvider, err error) {
	cur := gui.State[State](win)
	if cur.SFTPViewer != v {
		return
	}
	if err != nil {
		cur.SFTPViewer = nil
		win.InvalidateLayout()
		win.InvalidateRender()
		c.restoreAfterViewer(win, cur, v.SessionID)
		msg := errtext.Text(err)
		switch {
		case errors.Is(err, sftp.ErrNotRegularFile):
			msg = i18n.T("sftp.view_not_file")
		case errors.Is(err, sftp.ErrFileTooLarge):
			msg = i18n.T("sftp.view_too_large")
		default:
			if !viewerBusinessError(err) {
				applog.L().Error("load remote file for view failed",
					zap.String("sessionID", v.SessionID), zap.String("path", v.Path), zap.Error(err))
			}
		}
		c.toast(gui.ToastError, "", i18n.Tf("sftp.view_failed", v.Name, msg))
		return
	}
	v.Buffer = buf
	v.Decorations = decos
	v.Loading = false
	win.InvalidateLayout()
	win.InvalidateRender()
	win.SetFocus("sftp-viewer" + gui.IDSep + v.EditorID)
}

// viewerBusinessError reports remote-file errors that only belong in the UI toast.
func viewerBusinessError(err error) bool {
	return errors.Is(err, sftp.ErrFileTooLarge) ||
		errors.Is(err, sftp.ErrNotRegularFile) ||
		os.IsNotExist(err) || os.IsPermission(err)
}

// SFTPCloseViewer closes the read-only viewer and restores SFTP focus.
func (c *Controller) SFTPCloseViewer(w *gui.Window, sessID string) {
	if w == nil {
		return
	}
	st := gui.State[State](w)
	if st.SFTPViewer == nil {
		return
	}
	if sessID == "" {
		sessID = st.SFTPViewer.SessionID
	}
	st.SFTPViewer = nil
	w.InvalidateLayout()
	w.InvalidateRender()
	c.restoreAfterViewer(w, st, sessID)
}

func (c *Controller) restoreAfterViewer(w *gui.Window, st *State, sessID string) {
	if st.SFTP[sessID] != nil {
		c.placeSFTPFocus(w, st, sessID)
	} else {
		c.focusActiveTerm(st)
	}
}

// HandleViewerEvent closes the viewer on an unhandled Escape key. Neither the
// editor nor the modal consumes Escape, so all focus states route here.
func (c *Controller) HandleViewerEvent(w *gui.Window, e *gui.Event, st *State) bool {
	if w == nil || e == nil || st == nil || st.SFTPViewer == nil {
		return false
	}
	if e.Type != gui.EventKeyDown || e.KeyCode != gui.KeyEscape {
		return false
	}
	c.SFTPCloseViewer(w, st.SFTPViewer.SessionID)
	e.IsHandled = true
	return true
}

// clearSFTPViewer drops the viewer when its owning session goes away.
func clearSFTPViewer(st *State, sessID string) {
	if st != nil && st.SFTPViewer != nil && st.SFTPViewer.SessionID == sessID {
		st.SFTPViewer = nil
	}
}
