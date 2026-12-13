package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"

	fork "github.com/brf-tech/filex/backend/db/migrations/filexnas"
	"github.com/pressly/goose/v3"
)

const forkVersionTable = "filexnas_db_version"

// migrateFilexnas separates the old fork's 42–46 from the upstream sequence.
// The SQL remains byte-for-byte unchanged. Future fork migrations belong here,
// not in upstream's directories. Call only during startup, before serving.
func migrateFilexnas(ctx context.Context, drv Driver, conn *sql.DB) error {
	if err := goose.SetDialect(drv.Dialect()); err != nil {
		return err
	}
	if err := preflightFilexnasIdentities(ctx, drv, conn); err != nil {
		return err
	}
	originalTable := goose.TableName()
	defer goose.SetTableName(originalTable)
	defer goose.SetBaseFS(nil)
	goose.SetTableName("goose_db_version")
	version, err := goose.EnsureDBVersionContext(ctx, conn)
	if err != nil {
		return err
	}
	groups, err := migrationTableExists(ctx, conn, drv.Name(), "user_groups")
	if err != nil {
		return err
	}
	apps, err := migrationTableExists(ctx, conn, drv.Name(), "app_plugins")
	if err != nil {
		return err
	}
	goose.SetTableName(forkVersionTable)
	forkVersion, err := goose.EnsureDBVersionContext(ctx, conn)
	if err != nil {
		return err
	}
	legacyGroups := false
	if groups {
		legacyGroups, err = migrationHasColumn(ctx, conn, "user_groups", "external_id")
		if err != nil {
			return err
		}
	}
	if legacyGroups && forkVersion == 0 {
		// Without both the old fork's schema and its bounded history this is not
		// a database whose bookkeeping we know how to move. Never guess.
		if apps || version < 42 || version > 46 {
			return fmt.Errorf("migrate: ambiguous filexnas history (upstream=%d); restore or inspect a backup before upgrading", version)
		}
		probes := []string{"user_groups", "acl_drafts", "acl_active", "external_identities", "org_sync_state"}
		for n := int64(42); n <= version; n++ {
			exists, err := migrationTableExists(ctx, conn, drv.Name(), probes[n-42])
			if err != nil {
				return err
			}
			if !exists {
				return fmt.Errorf("migrate: filexnas version %d lacks its schema", n)
			}
		}
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err = tx.ExecContext(ctx, `INSERT INTO filexnas_db_version (version_id, is_applied, tstamp) SELECT version_id, is_applied, tstamp FROM goose_db_version WHERE version_id BETWEEN 42 AND 46 ORDER BY id`); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `DELETE FROM goose_db_version WHERE version_id BETWEEN 42 AND 46`); err != nil {
			return err
		}
		if err = tx.Commit(); err != nil {
			return err
		}
		version = 41
	}
	goose.SetTableName("goose_db_version")
	goose.SetBaseFS(drv.MigrationsFS())
	if version < 41 {
		if err := goose.UpToContext(ctx, conn, ".", 41); err != nil {
			return err
		}
	}
	dialect := drv.Name()
	if dialect == "sqlite3" {
		dialect = "sqlite"
	}
	customFS, err := fs.Sub(fork.FS, dialect)
	if err != nil {
		return err
	}
	if groups && !legacyGroups && forkVersion == 0 {
		customFS, err = stockForkMigrations(ctx, conn, dialect, customFS)
		if err != nil {
			return err
		}
	}
	goose.SetTableName(forkVersionTable)
	goose.SetBaseFS(customFS)
	if err := goose.UpToContext(ctx, conn, ".", 46); err != nil {
		return fmt.Errorf("migrate filexnas: %w", err)
	}
	return prepareFilexnasGroups(ctx, drv, conn)
}

func migrationTableExists(ctx context.Context, conn *sql.DB, dialect, table string) (bool, error) {
	var n int
	var err error
	switch dialect {
	case "sqlite", "sqlite3":
		err = conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&n)
	case "postgres":
		err = conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=current_schema() AND table_name=$1`, table).Scan(&n)
	case "mysql":
		err = conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?`, table).Scan(&n)
	default:
		return false, fmt.Errorf("migrate: unsupported dialect %s", dialect)
	}
	return n > 0, err
}

// Run new extensions only after the legacy groups/identity bridge has finished.
func migrateFilexnasExtensions(ctx context.Context, drv Driver, conn *sql.DB) error {
	dialect := drv.Name()
	if dialect == "sqlite3" {
		dialect = "sqlite"
	}
	customFS, err := fs.Sub(fork.FS, dialect)
	if err != nil {
		return err
	}
	goose.SetBaseFS(customFS)
	defer goose.SetBaseFS(nil)
	goose.SetTableName(forkVersionTable)
	defer goose.SetTableName("goose_db_version")
	return goose.UpContext(ctx, conn, ".")
}
