package term

import "testing"

type blockInputWriter struct {
	n int
}

func (w *blockInputWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	return len(p), nil
}

func TestBlockInputDropsWriteRaw(t *testing.T) {
	pw := &blockInputWriter{}
	tm := &Term{pw: pw}
	tm.cfg.BlockInput = func() bool { return true }
	tm.writeRaw([]byte("hi"))
	if pw.n != 0 {
		t.Fatalf("wrote %d bytes; want 0", pw.n)
	}
}

func TestBlockInputDropsWriteBytes(t *testing.T) {
	pw := &blockInputWriter{}
	tm := &Term{pw: pw}
	tm.cfg.BlockInput = func() bool { return true }
	tm.cfg.OnInput = func([]byte, InputKind) {
		t.Fatal("OnInput must not fire when blocked")
	}
	tm.writeBytes([]byte("abc"))
	if pw.n != 0 {
		t.Fatalf("wrote %d bytes; want 0", pw.n)
	}
}

func TestBlockInputDropsPasteText(t *testing.T) {
	pw := &blockInputWriter{}
	tm := &Term{pw: pw}
	tm.cfg.BlockInput = func() bool { return true }
	tm.pasteText("secret")
	if pw.n != 0 {
		t.Fatalf("paste wrote %d bytes; want 0", pw.n)
	}
	tm.SendInput([]byte("secret"), InputPaste)
	if pw.n != 0 {
		t.Fatalf("SendInput paste wrote %d bytes; want 0", pw.n)
	}
}
