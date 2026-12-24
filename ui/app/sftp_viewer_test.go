package app

import (
	"testing"

	"github.com/go-gui-org/go-edit/edit/buffer"
	"github.com/go-gui-org/go-gui/gui"

	"github.com/ilaziness/vela/internal/sftp"
)

func TestIsViewableTextName(t *testing.T) {
	for _, name := range []string{
		"main.go", "README.MD", "config.yaml", "notes.txt", ".env",
		".gitignore", "Dockerfile.txt", "main.PY", "style.css",
	} {
		if !IsViewableTextName(name) {
			t.Errorf("IsViewableTextName(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"photo.png", "app.exe", "archive.zip", "archive.tar.gz", "noext", ""} {
		if IsViewableTextName(name) {
			t.Errorf("IsViewableTextName(%q) = true, want false", name)
		}
	}
}

func TestSFTPCanViewFile(t *testing.T) {
	if !SFTPCanViewFile(sftp.FileInfo{Name: "main.go", Size: sftp.MaxTextViewBytes}) {
		t.Fatal("1 MiB text file should be viewable")
	}
	if SFTPCanViewFile(sftp.FileInfo{Name: "main.go", Size: sftp.MaxTextViewBytes + 1}) {
		t.Fatal("over 1 MiB text file should not be viewable")
	}
	if SFTPCanViewFile(sftp.FileInfo{Name: "photo.png", Size: 10}) {
		t.Fatal("png file should not be viewable")
	}
	if SFTPCanViewFile(sftp.FileInfo{Name: "dir.go", IsDir: true}) {
		t.Fatal("directory should not be viewable")
	}
}

func TestFinishSFTPViewerLoadIgnoresStaleResult(t *testing.T) {
	st := &State{}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 400, Height: 300, State: st})
	current := &SFTPViewerState{SessionID: "s1", Path: "/new.go", Name: "new.go", Loading: true, EditorID: "e2"}
	old := &SFTPViewerState{SessionID: "s1", Path: "/old.go", Name: "old.go", Loading: true, EditorID: "e1"}
	st.SFTPViewer = current
	ctrl := &Controller{}
	ctrl.finishSFTPViewerLoad(w, old, buffer.New(), nil, nil)
	if st.SFTPViewer != current || current.Buffer != nil || !current.Loading {
		t.Fatal("stale load result overwrote the current viewer")
	}
}

func TestFinishSFTPViewerLoadFailureClearsViewer(t *testing.T) {
	st := &State{}
	w := gui.NewTestWindow(t, gui.WindowCfg{Width: 400, Height: 300, State: st})
	v := &SFTPViewerState{SessionID: "s1", Path: "/big.go", Name: "big.go", Loading: true, EditorID: "e1"}
	st.SFTPViewer = v
	ctrl := &Controller{}
	ctrl.finishSFTPViewerLoad(w, v, nil, nil, sftp.ErrFileTooLarge)
	if st.SFTPViewer != nil {
		t.Fatal("failed load should clear the viewer")
	}
}

func TestClearSFTPViewer(t *testing.T) {
	other := &SFTPViewerState{SessionID: "s2"}
	st := &State{SFTPViewer: other}
	clearSFTPViewer(st, "s1")
	if st.SFTPViewer != other {
		t.Fatal("viewer of another session was cleared")
	}
	clearSFTPViewer(st, "s2")
	if st.SFTPViewer != nil {
		t.Fatal("matching session viewer was not cleared")
	}
}
