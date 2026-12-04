package main

import (
	"log/slog"
	"os"

	permissions "github.com/aosanya/mwanachama-backend-permissions"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

var permissionsMount = specMount{
	module: "permissions",
	prefix: "PERMISSIONS",
	load:   permissions.LoadSpec,
	parse:  permissions.ParseSpec,
}

func buildPermissions(log *slog.Logger, hub *gorm.DB) permissions.PermissionsManager {
	if !permissionsMount.configured() {
		log.Info("no permissions mounted; the forms, reports and catalog mounts refuse every caller",
			"reason", "PERMISSIONS_INSTANCE and PERMISSIONS_SPEC are both unset")
		return nil
	}

	s, from, err := permissionsMount.resolve()
	if err != nil {
		log.Error("could not load the permissions spec", "from", from, "error", err.Error())
		os.Exit(1)
	}

	db, kept := permissionsDB(log, hub)

	if err := permissions.Migrate(db, s); err != nil {
		log.Error("could not migrate the permissions tables", "error", err.Error())
		os.Exit(1)
	}

	pm, err := permissions.NewPermissionsManager(db, s)
	if err != nil {
		log.Error("could not build the permissions manager", "error", err.Error())
		os.Exit(1)
	}

	log.Info("permissions mounted", "instance", s.Instance, "module", s.Module, "domain", s.Domain, "from", from, "database", kept)
	return pm
}

func permissionsDB(log *slog.Logger, hub *gorm.DB) (*gorm.DB, string) {
	dsn := os.Getenv(permissionsMount.prefix + "_DATABASE_URL")
	if dsn == "" {
		return hub, "the hub's own"
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		log.Error("could not open the permissions database", "error", err.Error())
		os.Exit(1)
	}
	limitModulePool(db)
	return db, "its own"
}
