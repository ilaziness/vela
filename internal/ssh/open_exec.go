package ssh

import (
	"fmt"
	"strings"

	"go.uber.org/zap"
)

// OpenExec opens a new PTY session on the same SSH client as linkID and
// runs command via session.Start (not a login shell). label overrides
// the tab/session display name when non-empty. The caller must Start the
// returned session through the usual termio path (AsTermio + hub + Term).
func (m *Manager) OpenExec(linkID, command, label string) (string, error) {
	command = strings.TrimSpace(command)
	if linkID == "" {
		return "", fmt.Errorf("link id is required")
	}
	if command == "" {
		return "", fmt.Errorf("exec command is required")
	}
	parent, err := m.GetSession(linkID)
	if err != nil {
		return "", err
	}
	// Same lock as Connect / closeClientIfNoConnections so a logout
	// cannot drop the shared client between the lookup and the store.
	lock := m.clientLock(parent.ClientKey)
	lock.Lock()
	defer lock.Unlock()

	parent, err = m.GetSession(linkID)
	if err != nil {
		return "", err
	}
	if parent.client == nil {
		return "", fmt.Errorf("%w: %s", ErrSessionNotFound, linkID)
	}
	if _, ok := m.clients.Load(parent.ClientKey); !ok {
		return "", fmt.Errorf("%w: %s", ErrSessionNotFound, linkID)
	}

	ep := parent.endpoint
	ep.StartupCmd = ""
	ep.Env = nil
	ep.ForwardAgent = false
	ep.Term = parent.term
	ep.Charset = parent.charset

	sess := newSession(m, parent.ClientKey, parent.client, ep)
	sess.execCmd = command
	sess.forwardAgent = false
	if label = strings.TrimSpace(label); label != "" {
		sess.label = label
	}
	m.sessions.Store(sess.ID, sess)
	m.logger.Debug("SSH OpenExec session created",
		zap.String("link", linkID),
		zap.String("id", sess.ID),
		zap.String("label", sess.label),
	)
	return sess.ID, nil
}
