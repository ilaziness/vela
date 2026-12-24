package sftp

import (
	"bytes"
	"errors"
	"io"
	"testing"
)

func TestReadLimited(t *testing.T) {
	payload := []byte("hello")

	got, err := readLimited(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		t.Fatalf("exact limit: unexpected error: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("exact limit: got %q want %q", got, payload)
	}

	got, err = readLimited(bytes.NewReader(payload), 10)
	if err != nil {
		t.Fatalf("under limit: unexpected error: %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("under limit: got %q want %q", got, payload)
	}

	_, err = readLimited(bytes.NewReader(payload), int64(len(payload)-1))
	if !errors.Is(err, ErrFileTooLarge) {
		t.Fatalf("over limit: got %v want ErrFileTooLarge", err)
	}
}

func TestReadLimitedPropagatesReadError(t *testing.T) {
	boom := errors.New("boom")
	_, err := readLimited(io.MultiReader(bytes.NewReader([]byte("ab")), errReader{boom}), 10)
	if !errors.Is(err, boom) {
		t.Fatalf("got %v want boom", err)
	}
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }
