package main

import (
	"context"
	"io"
	"log/slog"
	"testing"

	permissions "github.com/aosanya/mwanachama-backend-permissions"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

func TestPermissions_AreKeptInTheHubsDatabaseWhenNoneIsNamed(t *testing.T) {
	hub, err := gorm.Open(sqlite.Open(sqliteDSN("")), &gorm.Config{})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	t.Setenv("PERMISSIONS_DATABASE_URL", "")
	t.Setenv("PERMISSIONS_SPEC", "")
	t.Setenv("PERMISSIONS_INSTANCE", "")
	if buildPermissions(quiet, hub) != nil {
		t.Fatal("permissions were mounted with nothing set")
	}

	t.Setenv("PERMISSIONS_INSTANCE", "wakala")
	pm := buildPermissions(quiet, hub)
	if pm == nil {
		t.Fatal("permissions were not mounted")
	}
	ctx := context.Background()
	if _, err := pm.CreateRole(ctx, permissions.Role{Code: "viewer", Name: "Viewer"}); err != nil {
		t.Fatalf("CreateRole: %v", err)
	}
	tables, err := hub.Migrator().GetTables()
	if err != nil || len(tables) == 0 {
		t.Fatalf("the hub's database holds %v, %v; want the permissions tables", tables, err)
	}
}
