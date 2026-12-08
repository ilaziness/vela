package command

import (
	"testing"

	"go.uber.org/zap"

	"github.com/ilaziness/vela/internal/database"
	"github.com/ilaziness/vela/internal/usererr"
)

func testCommandService(t *testing.T) *Service {
	t.Helper()
	db := database.NewDatabase(t.TempDir(), zap.NewNop())
	if err := db.Initialize(); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	loader := func(string) ([]byte, error) {
		return []byte(`[]`), nil
	}
	return New(zap.NewNop(), db, loader, nil)
}

func TestUpdateUserSameKey(t *testing.T) {
	s := testCommandService(t)
	if err := s.SaveUser(UserCommand{
		Category: "ops", Name: "ls", Command: "ls", Description: "list",
	}); err != nil {
		t.Fatal(err)
	}
	before, err := s.db.UserCommandRepo.GetCommandByCategoryAndName("ops", "ls")
	if err != nil {
		t.Fatal(err)
	}
	created := before.CreatedAt
	if err := s.UpdateUser("ops", "ls", UserCommand{
		Category: "ops", Name: "ls", Command: "ls -la", Description: "detail",
	}); err != nil {
		t.Fatal(err)
	}
	after, err := s.db.UserCommandRepo.GetCommandByCategoryAndName("ops", "ls")
	if err != nil {
		t.Fatal(err)
	}
	if after.Command != "ls -la" || after.Description != "detail" {
		t.Fatalf("updated fields = %+v", after)
	}
	if !after.CreatedAt.Equal(created) {
		t.Fatalf("CreatedAt changed: %v → %v", created, after.CreatedAt)
	}
	if after.ID != before.ID {
		t.Fatalf("ID changed: %d → %d", before.ID, after.ID)
	}
}

func TestUpdateUserRename(t *testing.T) {
	s := testCommandService(t)
	if err := s.SaveUser(UserCommand{
		Category: "ops", Name: "ls", Command: "ls",
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateUser("ops", "ls", UserCommand{
		Category: "files", Name: "list", Command: "ls -h", Description: "human",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.UserCommandRepo.GetCommandByCategoryAndName("ops", "ls"); !database.IsNotFound(err) {
		t.Fatalf("old key still present: %v", err)
	}
	got, err := s.db.UserCommandRepo.GetCommandByCategoryAndName("files", "list")
	if err != nil {
		t.Fatal(err)
	}
	if got.Command != "ls -h" || got.Description != "human" {
		t.Fatalf("renamed = %+v", got)
	}
}

func TestUpdateUserRenameConflict(t *testing.T) {
	s := testCommandService(t)
	if err := s.SaveUser(UserCommand{Category: "a", Name: "one", Command: "1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveUser(UserCommand{Category: "a", Name: "two", Command: "2"}); err != nil {
		t.Fatal(err)
	}
	err := s.UpdateUser("a", "one", UserCommand{Category: "a", Name: "two", Command: "1b"})
	if usererr.CodeOf(err) != "command.already_exists" {
		t.Fatalf("err = %v (code %q)", err, usererr.CodeOf(err))
	}
}

func TestUpdateUserNotFound(t *testing.T) {
	s := testCommandService(t)
	err := s.UpdateUser("missing", "x", UserCommand{Category: "missing", Name: "x", Command: "echo"})
	if usererr.CodeOf(err) != "command.not_found" {
		t.Fatalf("err = %v (code %q)", err, usererr.CodeOf(err))
	}
}
