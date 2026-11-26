package agencies

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

var memberDatabases atomic.Int64

func registryWithMembers(t *testing.T, members map[string]string) (*registry, string) {
	t.Helper()
	dsn := fmt.Sprintf("file:wakala_members_%d?mode=memory&cache=shared", memberDatabases.Add(1))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			sqlDB.Close()
		}
	})
	built, err := NewRegistry(db)
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	reg := built.(*registry)
	ctx := context.Background()
	instance, err := reg.CreateInstance(ctx, "Town hall")
	if err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	for user, role := range members {
		if err := reg.AddMember(ctx, instance.ID, user, role); err != nil {
			t.Fatalf("AddMember %s: %v", user, err)
		}
	}
	return reg, instance.ID
}
