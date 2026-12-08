package command

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/database"
	"github.com/ilaziness/vela/internal/i18n"
	"github.com/ilaziness/vela/internal/usererr"
)

type BuiltinCommand struct {
	Name        string `json:"name"`
	Command     string `json:"command"`
	Description string `json:"description"`
}

type CategoryCommands struct {
	Category string           `json:"category"`
	Commands []BuiltinCommand `json:"commands"`
}

type UserCommand struct {
	Category    string `json:"category"`
	Name        string `json:"name"`
	Command     string `json:"command"`
	Description string `json:"description"`
	CreatedAt   int64  `json:"created_at"`
}

type History struct {
	Timestamp int64  `json:"timestamp"`
	Command   string `json:"command"`
}

type Info struct {
	Category    string `json:"category"`
	Name        string `json:"name"`
	Command     string `json:"command"`
	Description string `json:"description"`
	IsCustom    bool   `json:"is_custom"`
}

// LocaleLoader returns builtin command JSON for a language tag (en / zh-CN / zh-TW).
type LocaleLoader func(lang string) ([]byte, error)

type Service struct {
	logger  *zap.Logger
	db      *database.Database
	loader  LocaleLoader
	mu      sync.RWMutex
	builtin map[string][]BuiltinCommand
	sendFn  func(sessionID, cmd string) error
}

func New(logger *zap.Logger, db *database.Database, loader LocaleLoader, sendFn func(sessionID, cmd string) error) *Service {
	if logger == nil {
		logger = zap.NewNop()
	}
	s := &Service{logger: logger, db: db, loader: loader, sendFn: sendFn, builtin: map[string][]BuiltinCommand{}}
	if err := s.ReloadBuiltin(i18n.Language()); err != nil {
		logger.Error("load builtin commands failed", zap.Error(err))
	}
	return s
}

// LoaderFromFS reads data/commands/{lang}.json (or {lang}.json) from an embed FS.
func LoaderFromFS(fsys fs.FS, dir string) LocaleLoader {
	dir = strings.Trim(dir, "/")
	return func(lang string) ([]byte, error) {
		lang = i18n.Normalize(lang)
		candidates := []string{
			dir + "/" + lang + ".json",
			lang + ".json",
		}
		var last error
		for _, path := range candidates {
			data, err := fs.ReadFile(fsys, path)
			if err == nil {
				return data, nil
			}
			last = err
		}
		if lang != i18n.LangEn {
			return LoaderFromFS(fsys, dir)(i18n.LangEn)
		}
		return nil, last
	}
}

func (s *Service) load(data []byte) error {
	var categories []CategoryCommands
	if err := json.Unmarshal(data, &categories); err != nil {
		return fmt.Errorf("unmarshal builtin commands: %w", err)
	}
	next := make(map[string][]BuiltinCommand, len(categories))
	for _, cat := range categories {
		next[cat.Category] = cat.Commands
	}
	s.mu.Lock()
	s.builtin = next
	s.mu.Unlock()
	return nil
}

// ReloadBuiltin reloads display strings for the given language. Shell commands stay identical across locales.
func (s *Service) ReloadBuiltin(lang string) error {
	if s.loader == nil {
		return fmt.Errorf("builtin command loader not configured")
	}
	data, err := s.loader(lang)
	if err != nil {
		return err
	}
	return s.load(data)
}

func (s *Service) UserCommands() []UserCommand {
	dbCommands, err := s.db.UserCommandRepo.GetAllCommands()
	if err != nil {
		s.logger.Error("get user commands failed", zap.Error(err))
		return []UserCommand{}
	}
	out := make([]UserCommand, 0, len(dbCommands))
	for _, cmd := range dbCommands {
		out = append(out, UserCommand{
			Category: cmd.Category, Name: cmd.Name, Command: cmd.Command,
			Description: cmd.Description, CreatedAt: cmd.CreatedAt.UnixNano() / 1000000,
		})
	}
	return out
}

func (s *Service) SaveUser(cmd UserCommand) error {
	existing, err := s.db.UserCommandRepo.GetCommandByCategoryAndName(cmd.Category, cmd.Name)
	if err != nil && !database.IsNotFound(err) {
		return err
	}
	cmd.CreatedAt = time.Now().UnixNano() / 1000000
	dbCmd := &database.UserCommandDB{
		Category: cmd.Category, Name: cmd.Name, Command: cmd.Command,
		Description: cmd.Description, CreatedAt: time.Unix(cmd.CreatedAt/1000, 0),
	}
	if existing != nil {
		dbCmd.ID = existing.ID
		return s.db.UserCommandRepo.UpdateCommand(dbCmd)
	}
	_, err = s.db.UserCommandRepo.InsertCommand(dbCmd)
	return err
}

// UpdateUser updates an existing user command identified by (oldCategory, oldName).
// Category/name may change; created_at is left to the DB UPDATE. A new
// (category, name) that already belongs to another user command returns
// command.already_exists.
func (s *Service) UpdateUser(oldCategory, oldName string, cmd UserCommand) error {
	existing, err := s.db.UserCommandRepo.GetCommandByCategoryAndName(oldCategory, oldName)
	if database.IsNotFound(err) {
		return usererr.Coded("command.not_found", "Command not found: %s / %s", oldCategory, oldName)
	}
	if err != nil {
		return err
	}

	newCat, newName := cmd.Category, cmd.Name
	if newCat != oldCategory || newName != oldName {
		other, lookupErr := s.db.UserCommandRepo.GetCommandByCategoryAndName(newCat, newName)
		if lookupErr != nil && !database.IsNotFound(lookupErr) {
			return lookupErr
		}
		if other != nil {
			return usererr.Coded("command.already_exists", "Command already exists: %s / %s", newCat, newName)
		}
	}

	return s.db.UserCommandRepo.UpdateCommand(&database.UserCommandDB{
		ID:          existing.ID,
		Category:    newCat,
		Name:        newName,
		Command:     cmd.Command,
		Description: cmd.Description,
	})
}

func (s *Service) DeleteUser(category, name string) error {
	cmd, err := s.db.UserCommandRepo.GetCommandByCategoryAndName(category, name)
	if database.IsNotFound(err) {
		return usererr.Coded("command.not_found", "Command not found: %s / %s", category, name)
	}
	if err != nil {
		return err
	}
	return s.db.UserCommandRepo.DeleteCommand(cmd.ID)
}

func (s *Service) History() []History {
	rows, err := s.db.CommandHistoryRepo.GetHistory()
	if err != nil {
		s.logger.Error("get command history failed", zap.Error(err))
		return []History{}
	}
	out := make([]History, 0, len(rows))
	for _, h := range rows {
		out = append(out, History{Command: h.Command, Timestamp: h.Timestamp.UnixNano() / 1000000})
	}
	return out
}

// maxHistoryCmdRunes caps recorded commands; longer lines are almost
// always pasted blobs, not reusable snippets.
const maxHistoryCmdRunes = 100

func (s *Service) AddHistory(cmd string) error {
	cmd = strings.TrimSpace(cmd)
	runes := utf8.RuneCountInString(cmd)
	if runes < 2 || runes > maxHistoryCmdRunes {
		return nil
	}
	now := time.Now()
	touched, err := s.db.CommandHistoryRepo.TouchHistory(cmd, now)
	if err != nil {
		s.logger.Error("touch command history failed", zap.Error(err))
	}
	if touched {
		return nil
	}
	_, err = s.db.CommandHistoryRepo.InsertHistory(&database.CommandHistoryDB{Command: cmd, Timestamp: now})
	return err
}

func (s *Service) ClearHistory() error {
	return s.db.CommandHistoryRepo.ClearHistory()
}

// DeleteHistory removes one command from the history list.
func (s *Service) DeleteHistory(cmd string) error {
	return s.db.CommandHistoryRepo.DeleteHistoryByCommand(strings.TrimSpace(cmd))
}

func (s *Service) Builtin() map[string][]BuiltinCommand {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make(map[string][]BuiltinCommand, len(s.builtin))
	for k, v := range s.builtin {
		cp := make([]BuiltinCommand, len(v))
		copy(cp, v)
		out[k] = cp
	}
	return out
}

func (s *Service) All() map[string][]Info {
	result := make(map[string][]Info)
	s.mu.RLock()
	for category, cmds := range s.builtin {
		for _, cmd := range cmds {
			result[category] = append(result[category], Info{
				Category: category, Name: cmd.Name, Command: cmd.Command, Description: cmd.Description,
			})
		}
	}
	s.mu.RUnlock()
	for _, cmd := range s.UserCommands() {
		replaced := false
		for i, existing := range result[cmd.Category] {
			if existing.Name == cmd.Name {
				result[cmd.Category][i] = Info{Category: cmd.Category, Name: cmd.Name, Command: cmd.Command, Description: cmd.Description, IsCustom: true}
				replaced = true
				break
			}
		}
		if !replaced {
			result[cmd.Category] = append(result[cmd.Category], Info{Category: cmd.Category, Name: cmd.Name, Command: cmd.Command, Description: cmd.Description, IsCustom: true})
		}
	}
	return result
}

func (s *Service) Send(command string, sessionIDs []string) error {
	if s.sendFn == nil {
		return usererr.Coded("command.ssh_unavailable", "SSH service is not initialized")
	}
	var lastErr error
	for _, id := range sessionIDs {
		if err := s.sendFn(id, command); err != nil {
			s.logger.Error("send command failed", zap.String("session", id), zap.Error(err))
			lastErr = err
		}
	}
	if lastErr == nil {
		if err := s.AddHistory(command); err != nil {
			s.logger.Error("record command history failed", zap.Error(err))
		}
	}
	return lastErr
}
