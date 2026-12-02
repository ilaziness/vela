package app

import (
	"bytes"
	"testing"

	"github.com/go-gui-org/go-term/term"
)

func TestInsertCommandPayloadSingleLine(t *testing.T) {
	payload, kind := insertCommandPayload("ls -la /tmp")
	if kind != term.InputKey {
		t.Fatalf("kind = %v, want InputKey", kind)
	}
	if !bytes.Equal(payload, []byte("ls -la /tmp")) {
		t.Fatalf("payload = %q, want exact command without CR/LF", payload)
	}
	if bytes.ContainsAny(payload, "\r\n") {
		t.Fatal("single-line insert must not include CR/LF")
	}
}

func TestInsertCommandPayloadMultiLine(t *testing.T) {
	cmd := "echo one\necho two"
	payload, kind := insertCommandPayload(cmd)
	if kind != term.InputPaste {
		t.Fatalf("kind = %v, want InputPaste", kind)
	}
	if !bytes.Equal(payload, []byte(cmd)) {
		t.Fatalf("payload = %q, want original multi-line text", payload)
	}
}

func TestInsertCommandPayloadCR(t *testing.T) {
	cmd := "line1\rline2"
	payload, kind := insertCommandPayload(cmd)
	if kind != term.InputPaste {
		t.Fatalf("kind = %v, want InputPaste for CR", kind)
	}
	if !bytes.Equal(payload, []byte(cmd)) {
		t.Fatalf("payload = %q", payload)
	}
}

func TestInsertCommandNoopWithoutTerm(t *testing.T) {
	st := &State{
		ActiveTab: "t1",
		Tabs:      []Tab{sshSessionTab()},
	}
	w := newTestWindow(t, st)
	c := &Controller{}
	// No panic when the session has no Term widget yet.
	c.InsertCommand(w, "t1", "uptime")
	c.InsertCommand(w, "missing", "uptime")
	c.InsertCommand(w, "t1", "")
}
