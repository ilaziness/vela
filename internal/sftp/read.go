package sftp

import (
	"errors"
	"io"
)

// MaxTextViewBytes is the largest remote file the read-only viewer accepts.
const MaxTextViewBytes int64 = 1 << 20

// ErrFileTooLarge reports a remote file over the viewer's byte limit.
var ErrFileTooLarge = errors.New("remote file too large")

// ErrNotRegularFile reports a remote directory or non-regular file.
var ErrNotRegularFile = errors.New("remote target is not a regular file")

// readLimited reads at most max bytes from r and rejects anything larger.
func readLimited(r io.Reader, max int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, ErrFileTooLarge
	}
	return data, nil
}

// ReadFileBytes reads a regular remote file into memory without touching local disk.
func (sft *Manager) ReadFileBytes(sessionID, remotePath string, maxBytes int64) ([]byte, error) {
	client, err := sft.getSftpClient(sessionID)
	if err != nil {
		return nil, err
	}
	info, err := client.Stat(remotePath)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, ErrNotRegularFile
	}
	if info.Size() > maxBytes {
		return nil, ErrFileTooLarge
	}
	f, err := client.Open(remotePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return readLimited(f, maxBytes)
}
