package bookmark

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/database"
	"github.com/ilaziness/vela/internal/secret"
)

func testJSONService(t *testing.T) *Service {
	t.Helper()
	db := database.NewDatabase(t.TempDir(), zap.NewNop())
	if err := db.Initialize(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.BookmarkRepo.InsertGroup(&database.BookmarkGroupDB{Name: DefaultGroupName}); err != nil {
		t.Fatal(err)
	}
	return New(zap.NewNop(), db, func(string) (string, error) { return "master", nil }, nil, nil,
		func(string) (string, error) { return "", os.ErrNotExist }, nil)
}

func TestExportImportJSONRoundTrip(t *testing.T) {
	svc := testJSONService(t)
	id, err := svc.Save(Bookmark{
		GroupName: DefaultGroupName, Title: "prod", Protocol: "ssh",
		Host: "10.0.0.1", Port: 22, User: "root", Password: "secret",
		StartupCmd: "uname", Tags: []string{"a"}, Color: "red",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.db.SSHTunnelRepo.Insert(&database.SSHTunnelDB{
		ID: "tun-1", BookmarkID: id, TunnelType: "local",
		LocalAddr: "127.0.0.1:8080", RemoteAddr: "db:3306",
	}); err != nil {
		t.Fatal(err)
	}

	raw, warns, err := svc.ExportJSON("", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(warns) != 0 {
		t.Fatalf("warnings=%v", warns)
	}
	if strings.Contains(string(raw), `"password"`) || strings.Contains(string(raw), PasswordMask) {
		t.Fatalf("secrets leaked: %s", raw)
	}
	var doc fileDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Format != jsonFileFormat || doc.Version != jsonFileVersion || doc.IncludeSecrets {
		t.Fatalf("header=%+v", doc)
	}
	if len(doc.Groups) != 1 || len(doc.Groups[0].Bookmarks) != 1 {
		t.Fatalf("groups=%+v", doc.Groups)
	}
	if len(doc.Groups[0].Bookmarks[0].Tunnels) != 1 {
		t.Fatalf("tunnels=%+v", doc.Groups[0].Bookmarks[0].Tunnels)
	}

	path := filepath.Join(t.TempDir(), "bm.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	svc2 := testJSONService(t)
	res, err := svc2.ImportJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 || res.Updated != 0 {
		t.Fatalf("result=%+v", res)
	}
	items, err := svc2.ListItems()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Title != "prod" || items[0].Host != "10.0.0.1" {
		t.Fatalf("items=%+v", items)
	}
	got, err := svc2.Get(items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Password != "" {
		t.Fatalf("imported password ciphertext=%q", got.Password)
	}
	tunnels, err := svc2.db.SSHTunnelRepo.ListByBookmark(items[0].ID)
	if err != nil || len(tunnels) != 1 || tunnels[0].RemoteAddr != "db:3306" {
		t.Fatalf("tunnels=%v err=%v", tunnels, err)
	}
}

func TestImportJSONUpdateKeepsSecrets(t *testing.T) {
	svc := testJSONService(t)
	id, err := svc.Save(Bookmark{
		GroupName: DefaultGroupName, Title: "prod", Protocol: "ssh",
		Host: "old", Port: 22, User: "root", Password: "keep-me",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := svc.ExportJSON("", false)
	if err != nil {
		t.Fatal(err)
	}
	var doc fileDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc.Groups[0].Bookmarks[0].Host = "new.example"
	doc.Groups[0].Bookmarks[0].Password = "should-ignore"
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bm.json")
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := svc.ImportJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Updated != 1 || res.Created != 0 {
		t.Fatalf("result=%+v", res)
	}
	got, err := svc.GetDecrypted(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Host != "new.example" {
		t.Fatalf("host=%q", got.Host)
	}
	if got.Password != "keep-me" {
		t.Fatalf("password=%q", got.Password)
	}
}

func TestImportJSONWithSecretsReplacesPassword(t *testing.T) {
	svc := testJSONService(t)
	id, err := svc.Save(Bookmark{
		GroupName: DefaultGroupName, Title: "prod", Protocol: "ssh",
		Host: "h", Port: 22, User: "root", Password: "old",
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := svc.ExportJSON("", true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"password": "old"`) {
		t.Fatalf("expected plaintext password: %s", raw)
	}
	var doc fileDocument
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc.Groups[0].Bookmarks[0].Password = "new-pass"
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bm.json")
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ImportJSON(path); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetDecrypted(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Password != "new-pass" {
		t.Fatalf("password=%q", got.Password)
	}
}

func TestImportJSONDoesNotInsertPasswordMask(t *testing.T) {
	svc := testJSONService(t)
	doc := fileDocument{
		Format: jsonFileFormat, Version: jsonFileVersion,
		Groups: []fileGroup{{
			Name: DefaultGroupName,
			Bookmarks: []fileBookmark{{
				Title: "fresh", Protocol: "ssh", Host: "h", Port: 22, User: "u",
			}},
		}},
	}
	raw, _ := json.Marshal(doc)
	path := filepath.Join(t.TempDir(), "bm.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := svc.ImportJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 {
		t.Fatalf("result=%+v", res)
	}
	items, _ := svc.ListItems()
	got, err := svc.Get(items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Password != "" {
		t.Fatalf("new bookmark should have empty password, got %q", got.Password)
	}
}

func TestImportJSONRemapsProxyJump(t *testing.T) {
	src := testJSONService(t)
	jumpID, err := src.Save(Bookmark{
		GroupName: DefaultGroupName, Title: "jump", Protocol: "ssh",
		Host: "10.0.0.1", Port: 22, User: "j",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.Save(Bookmark{
		GroupName: DefaultGroupName, Title: "target", Protocol: "ssh",
		Host: "10.0.0.2", Port: 22, User: "t", ProxyJumpID: jumpID,
	}); err != nil {
		t.Fatal(err)
	}
	raw, _, err := src.ExportJSON("", false)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bm.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	dst := testJSONService(t)
	res, err := dst.ImportJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 2 {
		t.Fatalf("result=%+v", res)
	}
	items, _ := dst.ListItems()
	var jid, tid string
	for _, it := range items {
		switch it.Title {
		case "jump":
			jid = it.ID
		case "target":
			tid = it.ID
		}
	}
	target, err := dst.Get(tid)
	if err != nil {
		t.Fatal(err)
	}
	if target.ProxyJumpID != jid {
		t.Fatalf("jump=%q want %q", target.ProxyJumpID, jid)
	}
}

func TestImportJSONClearsMissingSSHKey(t *testing.T) {
	svc := testJSONService(t)
	doc := fileDocument{
		Format: jsonFileFormat, Version: jsonFileVersion,
		Groups: []fileGroup{{
			Name: DefaultGroupName,
			Bookmarks: []fileBookmark{{
				Title: "k", Protocol: "ssh", Host: "h", Port: 22, User: "u",
				SshKeyID: "missing-key",
			}},
		}},
	}
	raw, _ := json.Marshal(doc)
	path := filepath.Join(t.TempDir(), "bm.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := svc.ImportJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 {
		t.Fatalf("result=%+v", res)
	}
	if len(res.Warnings) == 0 {
		t.Fatal("expected key warning")
	}
	items, _ := svc.ListItems()
	got, _ := svc.Get(items[0].ID)
	if got.SshKeyID != "" {
		t.Fatalf("ssh_key_id=%q", got.SshKeyID)
	}
}

func TestImportJSONSerialAndLegacyGroup(t *testing.T) {
	svc := testJSONService(t)
	doc := fileDocument{
		Format: jsonFileFormat, Version: jsonFileVersion,
		Groups: []fileGroup{{
			Name: LegacyDefaultGroupName,
			Bookmarks: []fileBookmark{{
				Title: "tty", Protocol: "serial", SerialDevice: "COM3", BaudRate: 115200,
			}},
		}},
	}
	raw, _ := json.Marshal(doc)
	path := filepath.Join(t.TempDir(), "bm.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := svc.ImportJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 {
		t.Fatalf("result=%+v", res)
	}
	items, _ := svc.ListItems()
	if items[0].GroupName != DefaultGroupName || items[0].Protocol != "serial" {
		t.Fatalf("item=%+v", items[0])
	}
	got, _ := svc.Get(items[0].ID)
	if got.SerialDevice != "COM3" || got.BaudRate != 115200 {
		t.Fatalf("serial=%+v", got)
	}
}

func TestPeekJSONIncludeSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bm.json")
	if err := os.WriteFile(path, []byte(`{"format":"vela-bookmarks","version":1,"include_secrets":true,"groups":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	on, err := PeekJSONIncludeSecrets(path)
	if err != nil || !on {
		t.Fatalf("on=%v err=%v", on, err)
	}
	if err := os.WriteFile(path, []byte(`{"format":"nope","version":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := PeekJSONIncludeSecrets(path); err == nil {
		t.Fatal("expected format error")
	}
}

func TestImportJSONDuplicateTitleWarning(t *testing.T) {
	svc := testJSONService(t)
	doc := fileDocument{
		Format: jsonFileFormat, Version: jsonFileVersion,
		Groups: []fileGroup{{
			Name: DefaultGroupName,
			Bookmarks: []fileBookmark{
				{Title: "dup", Protocol: "ssh", Host: "a", Port: 22, User: "u"},
				{Title: "dup", Protocol: "ssh", Host: "b", Port: 22, User: "u"},
			},
		}},
	}
	raw, _ := json.Marshal(doc)
	path := filepath.Join(t.TempDir(), "bm.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := svc.ImportJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if res.Created != 1 || len(res.Warnings) == 0 {
		t.Fatalf("result=%+v", res)
	}
}

func TestExportJSONIncludeSecrets(t *testing.T) {
	svc := testJSONService(t)
	login, err := secret.Encrypt("master", "login-secret")
	if err != nil {
		t.Fatal(err)
	}
	g, err := svc.db.BookmarkRepo.GetGroupByName(DefaultGroupName)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if err := svc.db.BookmarkRepo.InsertBookmark(&database.BookmarkDB{
		ID: "bm-x", GroupID: g.ID, Title: "x", Protocol: "ssh", Host: "h", Port: 22, User: "u",
		Password: login, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	raw, _, err := svc.ExportJSON("", true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "login-secret") {
		t.Fatalf("missing plaintext: %s", raw)
	}
	if strings.Contains(string(raw), login) {
		t.Fatalf("ciphertext leaked")
	}
}
