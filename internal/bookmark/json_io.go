package bookmark

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"

	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/database"
	"github.com/ilaziness/vela/internal/usererr"
	"github.com/ilaziness/vela/internal/utils"
)

const (
	jsonFileFormat  = "vela-bookmarks"
	jsonFileVersion = 1
)

// JSONImportResult summarizes a native bookmark JSON import.
type JSONImportResult struct {
	Created  int
	Updated  int
	Warnings []string
}

type fileDocument struct {
	Format         string      `json:"format"`
	Version        int         `json:"version"`
	IncludeSecrets bool        `json:"include_secrets"`
	Groups         []fileGroup `json:"groups"`
}

type fileGroup struct {
	Name      string         `json:"name"`
	Icon      string         `json:"icon,omitempty"`
	Bookmarks []fileBookmark `json:"bookmarks"`
}

type fileBookmark struct {
	ID                 string       `json:"id,omitempty"`
	Title              string       `json:"title"`
	Protocol           string       `json:"protocol"`
	Host               string       `json:"host,omitempty"`
	Port               int          `json:"port,omitempty"`
	PrivateKey         string       `json:"private_key,omitempty"`
	PrivateKeyPassword string       `json:"private_key_password,omitempty"`
	ProxyJumpID        string       `json:"proxy_jump_id,omitempty"`
	User               string       `json:"user,omitempty"`
	Password           string       `json:"password,omitempty"`
	Icon               string       `json:"icon,omitempty"`
	SshKeyID           string       `json:"ssh_key_id,omitempty"`
	Certificate        string       `json:"certificate,omitempty"`
	ForwardAgent       bool         `json:"forward_agent,omitempty"`
	ProxyMode          string       `json:"proxy_mode,omitempty"`
	ProxyType          string       `json:"proxy_type,omitempty"`
	ProxyHost          string       `json:"proxy_host,omitempty"`
	ProxyPort          int          `json:"proxy_port,omitempty"`
	ProxyUser          string       `json:"proxy_user,omitempty"`
	ProxyPassword      string       `json:"proxy_password,omitempty"`
	StartupCmd         string       `json:"startup_cmd,omitempty"`
	EnvVars            string       `json:"env_vars,omitempty"`
	Term               string       `json:"term,omitempty"`
	Charset            string       `json:"charset,omitempty"`
	SerialDevice       string       `json:"serial_device,omitempty"`
	BaudRate           int          `json:"baud_rate,omitempty"`
	DataBits           int          `json:"data_bits,omitempty"`
	Parity             string       `json:"parity,omitempty"`
	StopBits           int          `json:"stop_bits,omitempty"`
	FlowControl        string       `json:"flow_control,omitempty"`
	Tags               []string     `json:"tags,omitempty"`
	Color              string       `json:"color,omitempty"`
	Tunnels            []fileTunnel `json:"tunnels"`
}

type fileTunnel struct {
	TunnelType string `json:"tunnel_type"`
	LocalAddr  string `json:"local_addr,omitempty"`
	RemoteAddr string `json:"remote_addr,omitempty"`
	RemotePort int    `json:"remote_port,omitempty"`
}

type jsonImportPending struct {
	realID     string
	fileJumpID string
	title      string
	tunnels    []fileTunnel
}

// PeekJSONIncludeSecrets reports whether a bookmark JSON file requests secret import.
func PeekJSONIncludeSecrets(path string) (bool, error) {
	doc, err := readJSONDocument(path)
	if err != nil {
		return false, err
	}
	return doc.IncludeSecrets, nil
}

// ExportJSON builds a vela-bookmarks document for groupName (empty = all groups).
func (s *Service) ExportJSON(groupName string, includeSecrets bool) ([]byte, []string, error) {
	var warnings []string
	groups, err := s.ListGrouped()
	if err != nil {
		return nil, nil, err
	}

	selected := map[string]Bookmark{}
	order := make([]string, 0)
	groupByID := map[string]string{}
	groupIcon := map[string]string{}
	for _, g := range groups {
		if g == nil {
			continue
		}
		groupIcon[g.Name] = g.Icon
		if groupName != "" && g.Name != groupName {
			continue
		}
		for _, b := range g.Bookmarks {
			exp, w, err := s.bookmarkForExport(b.ID, includeSecrets)
			if err != nil {
				return nil, nil, err
			}
			warnings = append(warnings, w...)
			selected[exp.ID] = *exp
			groupByID[exp.ID] = g.Name
			order = append(order, exp.ID)
		}
	}

	for i := 0; i < len(order); i++ {
		id := selected[order[i]].ProxyJumpID
		for id != "" {
			if _, ok := selected[id]; ok {
				break
			}
			exp, w, err := s.bookmarkForExport(id, includeSecrets)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("jump %s: %v", id, err))
				break
			}
			warnings = append(warnings, w...)
			selected[exp.ID] = *exp
			groupByID[exp.ID] = exp.GroupName
			order = append(order, exp.ID)
			id = exp.ProxyJumpID
		}
	}

	if len(selected) == 0 {
		s.logger.Debug("bookmark json export empty", zap.String("group", groupName))
		return nil, warnings, nil
	}

	fileByGroup := map[string][]fileBookmark{}
	seenGroup := map[string]bool{}
	var groupOrder []string
	appendGroup := func(name string) {
		if seenGroup[name] {
			return
		}
		seenGroup[name] = true
		groupOrder = append(groupOrder, name)
	}
	for _, g := range groups {
		if g == nil {
			continue
		}
		appendGroup(g.Name)
	}
	for _, id := range order {
		gname := groupByID[id]
		appendGroup(gname)
		fb, err := s.toFileBookmark(selected[id])
		if err != nil {
			return nil, nil, err
		}
		fileByGroup[gname] = append(fileByGroup[gname], fb)
	}

	doc := fileDocument{
		Format:         jsonFileFormat,
		Version:        jsonFileVersion,
		IncludeSecrets: includeSecrets,
		Groups:         make([]fileGroup, 0, len(groupOrder)),
	}
	for _, name := range groupOrder {
		bms := fileByGroup[name]
		if len(bms) == 0 {
			continue
		}
		doc.Groups = append(doc.Groups, fileGroup{
			Name:      name,
			Icon:      groupIcon[name],
			Bookmarks: bms,
		})
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	raw = append(raw, '\n')
	return raw, warnings, nil
}

// ImportJSON merges a vela-bookmarks file: match by group+title, else insert.
func (s *Service) ImportJSON(path string) (JSONImportResult, error) {
	res := JSONImportResult{Warnings: []string{}}
	doc, err := readJSONDocument(path)
	if err != nil {
		s.logger.Error("read bookmark json failed", zap.String("path", path), zap.Error(err))
		return res, err
	}

	seenTitle := map[string]map[string]bool{}
	idMap := map[string]string{}
	var pending []jsonImportPending

	for _, g := range doc.Groups {
		groupName := normalizeImportGroupName(g.Name)
		if err := s.ensureImportGroup(groupName, g.Icon); err != nil {
			return res, err
		}
		grp, err := s.db.BookmarkRepo.GetGroupByName(groupName)
		if err != nil {
			return res, err
		}
		if seenTitle[groupName] == nil {
			seenTitle[groupName] = map[string]bool{}
		}
		for _, fb := range g.Bookmarks {
			title := strings.TrimSpace(fb.Title)
			if title == "" {
				res.Warnings = append(res.Warnings, "skipped bookmark with empty title")
				continue
			}
			if seenTitle[groupName][title] {
				res.Warnings = append(res.Warnings, fmt.Sprintf("duplicate title %q in group %s; skipped", title, groupName))
				continue
			}
			seenTitle[groupName][title] = true

			b := fb.toBookmark(groupName, doc.IncludeSecrets)
			if err := s.sanitizeImportedKeyID(&b, &res.Warnings); err != nil {
				return res, err
			}

			existing, err := s.db.BookmarkRepo.GetBookmarkByTitleAndGroup(title, grp.ID)
			updating := err == nil && existing != nil
			if err != nil && !database.IsNotFound(err) {
				return res, err
			}

			b.ProxyJumpID = ""
			if updating {
				b.ID = existing.ID
				if !doc.IncludeSecrets {
					b.Password = PasswordMask
					b.PrivateKeyPassword = PasswordMask
					b.ProxyPassword = PasswordMask
				}
			} else {
				b.ID = ""
			}

			id, err := s.Save(b)
			if err != nil {
				s.logger.Warn("import bookmark json failed",
					zap.String("title", title), zap.Error(err))
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %v", title, err))
				continue
			}
			if fb.ID != "" {
				idMap[fb.ID] = id
			}
			if updating {
				res.Updated++
			} else {
				res.Created++
			}
			pending = append(pending, jsonImportPending{
				realID:     id,
				fileJumpID: strings.TrimSpace(fb.ProxyJumpID),
				title:      title,
				tunnels:    fb.Tunnels,
			})
		}
	}

	for _, p := range pending {
		jumpID := ""
		if p.fileJumpID != "" {
			mapped, ok := idMap[p.fileJumpID]
			if !ok {
				res.Warnings = append(res.Warnings, fmt.Sprintf("%s: proxy jump %q not in file", p.title, p.fileJumpID))
			} else {
				jumpID = mapped
			}
		}
		if err := s.setProxyJumpID(p.realID, jumpID); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: bind jump failed: %v", p.title, err))
		}
		if err := s.replaceTunnels(p.realID, p.tunnels); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: tunnels: %v", p.title, err))
		}
	}
	s.logger.Debug("bookmark json import done",
		zap.String("path", path),
		zap.Int("created", res.Created),
		zap.Int("updated", res.Updated),
		zap.Int("warnings", len(res.Warnings)))
	s.emit()
	return res, nil
}

func readJSONDocument(path string) (fileDocument, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fileDocument{}, err
	}
	var doc fileDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fileDocument{}, usererr.Coded("bookmark.import_bookmarks_invalid", "Invalid bookmark file: %s", err.Error())
	}
	if doc.Format != jsonFileFormat {
		return fileDocument{}, usererr.Coded("bookmark.import_bookmarks_format", "Unsupported bookmark file format")
	}
	if doc.Version != jsonFileVersion {
		return fileDocument{}, usererr.Coded("bookmark.import_bookmarks_version", "Unsupported bookmark file version: %s", strconv.Itoa(doc.Version))
	}
	return doc, nil
}

func normalizeImportGroupName(name string) string {
	name = strings.TrimSpace(name)
	switch name {
	case "", LegacyDefaultGroupName:
		return DefaultGroupName
	default:
		return name
	}
}

func (s *Service) ensureImportGroup(name, icon string) error {
	if _, err := s.db.BookmarkRepo.GetGroupByName(name); err == nil {
		return nil
	} else if !database.IsNotFound(err) {
		return err
	}
	if err := s.AddGroup(name); err != nil {
		return err
	}
	if strings.TrimSpace(icon) == "" {
		return nil
	}
	return s.UpdateGroup(name, name, icon)
}

func (s *Service) bookmarkForExport(id string, includeSecrets bool) (*Bookmark, []string, error) {
	var warnings []string
	var b *Bookmark
	var err error
	if includeSecrets {
		b, err = s.GetDecrypted(id)
	} else {
		b, err = s.Get(id)
	}
	if err != nil {
		return nil, nil, err
	}
	if !includeSecrets {
		b.Password = ""
		b.PrivateKeyPassword = ""
		b.ProxyPassword = ""
	}
	if b.SshKeyID != "" {
		if _, err := s.db.SSHKeyRepo.Get(b.SshKeyID); err != nil {
			if !database.IsNotFound(err) {
				return nil, nil, err
			}
			warnings = append(warnings, fmt.Sprintf("%s: application SSH key %s not found", b.Title, b.SshKeyID))
		}
	}
	return b, warnings, nil
}

func (s *Service) toFileBookmark(b Bookmark) (fileBookmark, error) {
	tunnels, err := s.db.SSHTunnelRepo.ListByBookmark(b.ID)
	if err != nil {
		return fileBookmark{}, err
	}
	fb := fileBookmark{
		ID:                 b.ID,
		Title:              b.Title,
		Protocol:           b.Protocol,
		Host:               b.Host,
		Port:               b.Port,
		PrivateKey:         b.PrivateKey,
		PrivateKeyPassword: b.PrivateKeyPassword,
		ProxyJumpID:        b.ProxyJumpID,
		User:               b.User,
		Password:           b.Password,
		Icon:               b.Icon,
		SshKeyID:           b.SshKeyID,
		Certificate:        b.Certificate,
		ForwardAgent:       b.ForwardAgent,
		ProxyMode:          b.ProxyMode,
		ProxyType:          b.ProxyType,
		ProxyHost:          b.ProxyHost,
		ProxyPort:          b.ProxyPort,
		ProxyUser:          b.ProxyUser,
		ProxyPassword:      b.ProxyPassword,
		StartupCmd:         b.StartupCmd,
		EnvVars:            b.EnvVars,
		Term:               b.Term,
		Charset:            b.Charset,
		SerialDevice:       b.SerialDevice,
		BaudRate:           b.BaudRate,
		DataBits:           b.DataBits,
		Parity:             b.Parity,
		StopBits:           b.StopBits,
		FlowControl:        b.FlowControl,
		Tags:               b.Tags,
		Color:              b.Color,
		Tunnels:            make([]fileTunnel, 0, len(tunnels)),
	}
	for _, t := range tunnels {
		fb.Tunnels = append(fb.Tunnels, fileTunnel{
			TunnelType: t.TunnelType,
			LocalAddr:  t.LocalAddr,
			RemoteAddr: t.RemoteAddr,
			RemotePort: t.RemotePort,
		})
	}
	return fb, nil
}

func (fb fileBookmark) toBookmark(groupName string, includeSecrets bool) Bookmark {
	b := Bookmark{
		GroupName:    groupName,
		Title:        strings.TrimSpace(fb.Title),
		Protocol:     fb.Protocol,
		Host:         fb.Host,
		Port:         fb.Port,
		PrivateKey:   fb.PrivateKey,
		User:         fb.User,
		Icon:         fb.Icon,
		SshKeyID:     fb.SshKeyID,
		Certificate:  fb.Certificate,
		ForwardAgent: fb.ForwardAgent,
		ProxyMode:    fb.ProxyMode,
		ProxyType:    fb.ProxyType,
		ProxyHost:    fb.ProxyHost,
		ProxyPort:    fb.ProxyPort,
		ProxyUser:    fb.ProxyUser,
		StartupCmd:   fb.StartupCmd,
		EnvVars:      fb.EnvVars,
		Term:         fb.Term,
		Charset:      fb.Charset,
		SerialDevice: fb.SerialDevice,
		BaudRate:     fb.BaudRate,
		DataBits:     fb.DataBits,
		Parity:       fb.Parity,
		StopBits:     fb.StopBits,
		FlowControl:  fb.FlowControl,
		Tags:         fb.Tags,
		Color:        fb.Color,
	}
	if includeSecrets {
		b.Password = fb.Password
		b.PrivateKeyPassword = fb.PrivateKeyPassword
		b.ProxyPassword = fb.ProxyPassword
	}
	return b
}

func (s *Service) sanitizeImportedKeyID(b *Bookmark, warnings *[]string) error {
	if b.SshKeyID == "" {
		return nil
	}
	if _, err := s.db.SSHKeyRepo.Get(b.SshKeyID); err != nil {
		if !database.IsNotFound(err) {
			return err
		}
		*warnings = append(*warnings, fmt.Sprintf("%s: application SSH key %s not found; cleared", b.Title, b.SshKeyID))
		b.SshKeyID = ""
	}
	return nil
}

func (s *Service) replaceTunnels(bookmarkID string, tunnels []fileTunnel) error {
	if err := s.db.SSHTunnelRepo.DeleteByBookmark(bookmarkID); err != nil {
		return err
	}
	for _, t := range tunnels {
		typ := strings.TrimSpace(t.TunnelType)
		if typ == "" {
			continue
		}
		if err := s.db.SSHTunnelRepo.Insert(&database.SSHTunnelDB{
			ID:         utils.GenerateRandomID(),
			BookmarkID: bookmarkID,
			TunnelType: typ,
			LocalAddr:  t.LocalAddr,
			RemoteAddr: t.RemoteAddr,
			RemotePort: t.RemotePort,
		}); err != nil {
			return err
		}
	}
	return nil
}
