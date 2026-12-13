package db

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"strings"
	"testing/fstest"

	"github.com/pressly/goose/v3"
)

// Stock databases already have canonical groups. Historical fork SQL stays
// immutable; this overlay adapts adoption without replaying its old users schema.
func stockForkMigrations(ctx context.Context, conn *sql.DB, dialect string, source fs.FS) (fs.FS, error) {
	out := fstest.MapFS{}
	entries, err := fs.ReadDir(source, ".")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		b, e := fs.ReadFile(source, entry.Name())
		if e != nil {
			return nil, e
		}
		if strings.HasPrefix(entry.Name(), "00042_") {
			b = []byte("-- +goose Up\nSELECT 1;\n-- +goose Down\nSELECT 1;\n")
		}
		if dialect == "sqlite" && strings.HasPrefix(entry.Name(), "00045_") {
			var schema string
			if err := conn.QueryRowContext(ctx, `SELECT sql FROM sqlite_master WHERE type='table' AND name='users'`).Scan(&schema); err != nil {
				return nil, err
			}
			// The stock migrations spell this column email TEXT NOT NULL UNIQUE.
			next := strings.Replace(schema, "email TEXT NOT NULL", "email TEXT", 1)
			if next == schema && strings.Contains(schema, "email TEXT NOT NULL") {
				return nil, fmt.Errorf("migrate: cannot relax users.email")
			}
			next = strings.Replace(next, "CREATE TABLE users", "CREATE TABLE filexnas_users_upgrade", 1)
			next = strings.Replace(next, `CREATE TABLE "users"`, "CREATE TABLE filexnas_users_upgrade", 1)
			if !strings.Contains(next, "filexnas_users_upgrade") {
				return nil, fmt.Errorf("migrate: unrecognized stock users definition")
			}
			rows, e := conn.QueryContext(ctx, `SELECT sql FROM sqlite_master WHERE type='index' AND tbl_name='users' AND sql IS NOT NULL`)
			if e != nil {
				return nil, e
			}
			var indexes []string
			for rows.Next() {
				var s string
				if e = rows.Scan(&s); e != nil {
					rows.Close()
					return nil, e
				}
				indexes = append(indexes, s+";")
			}
			e = rows.Err()
			rows.Close()
			if e != nil {
				return nil, e
			}
			tail := string(b)
			tail = tail[strings.Index(tail, "CREATE TABLE IF NOT EXISTS external_identities"):]
			b = []byte("-- +goose NO TRANSACTION\n-- +goose Up\nPRAGMA foreign_keys=OFF;\nBEGIN IMMEDIATE;\nCREATE TEMP TABLE filexnas_users_sequence AS SELECT seq FROM sqlite_sequence WHERE name='users';\n" + next + ";\nINSERT INTO filexnas_users_upgrade SELECT * FROM users;\nDROP TABLE users;\nALTER TABLE filexnas_users_upgrade RENAME TO users;\nUPDATE sqlite_sequence SET seq=MAX(seq,COALESCE((SELECT seq FROM filexnas_users_sequence),0)) WHERE name='users';\nDROP TABLE filexnas_users_sequence;\n" + strings.Join(indexes, "\n") + "\n" + tail)
		}
		out[entry.Name()] = &fstest.MapFile{Data: b}
	}
	return out, nil
}

func migrationHasColumn(ctx context.Context, conn *sql.DB, table, column string) (bool, error) {
	rows, err := conn.QueryContext(ctx, `SELECT * FROM `+table+` WHERE 1=0`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	for _, c := range cols {
		if c == column {
			return true, err
		}
	}
	return false, err
}

// Rename before upstream 74 creates its table. A committed rename survives an
// interrupted upgrade; the post-upstream import below resumes transactionally.
func prepareFilexnasGroups(ctx context.Context, drv Driver, conn *sql.DB) error {
	exists, err := migrationTableExists(ctx, conn, drv.Name(), "user_groups")
	if err != nil || !exists {
		return err
	}
	legacy, err := migrationHasColumn(ctx, conn, "user_groups", "external_id")
	if err != nil || !legacy {
		return err
	}
	_, err = conn.ExecContext(ctx, `ALTER TABLE user_groups RENAME TO filexnas_legacy_groups`)
	return err
}

func finishFilexnasUpgrade(ctx context.Context, drv Driver, conn *sql.DB) error {
	goose.SetTableName(forkVersionTable)
	defer goose.SetTableName("goose_db_version")
	version, err := goose.EnsureDBVersionContext(ctx, conn)
	if err != nil || version >= 47 {
		return err
	}
	legacy, err := migrationTableExists(ctx, conn, drv.Name(), "filexnas_legacy_groups")
	if err != nil {
		return err
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// One upstream binding per account. Refuse ambiguous data before copying any
	// identity, instead of choosing one silently and locking its other identity out.
	var ambiguous int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT user_id FROM external_identities GROUP BY user_id HAVING COUNT(*)>1) x`).Scan(&ambiguous); err != nil {
		return err
	}
	if ambiguous > 0 {
		return fmt.Errorf("migrate: %d accounts have multiple SSO bindings; reconcile on a backup before upgrading", ambiguous)
	}
	_, err = tx.ExecContext(ctx, `UPDATE users SET oidc_issuer=(SELECT issuer FROM external_identities WHERE user_id=users.id),oidc_subject=(SELECT subject FROM external_identities WHERE user_id=users.id),auth_source='sso' WHERE id IN (SELECT user_id FROM external_identities)`)
	if err != nil {
		return err
	}
	enabledType := "INTEGER"
	if drv.Name() == "postgres" {
		enabledType = "BOOLEAN"
	}
	_, err = tx.ExecContext(ctx, `CREATE TABLE filexnas_group_metadata (group_id BIGINT PRIMARY KEY REFERENCES user_groups(id) ON DELETE CASCADE, source VARCHAR(16) NOT NULL, external_id VARCHAR(128), enabled `+enabledType+` NOT NULL)`)
	if err != nil {
		return err
	}
	if legacy {
		statements := []string{
			`INSERT INTO user_groups(id,name,provider_id,tenant_key,created_at,updated_at) SELECT id,name,provider_id,provider_id,created_at,updated_at FROM filexnas_legacy_groups`,
			`INSERT INTO filexnas_group_metadata(group_id,source,external_id,enabled) SELECT id,source,external_id,enabled FROM filexnas_legacy_groups`,
			`INSERT INTO user_group_members(group_id,user_id,source) SELECT group_id,user_id,source FROM group_memberships`,
			`INSERT INTO group_file_grants(id,group_id,storage_id,path_prefix,is_dir,level,created_at) SELECT id,group_id,storage_id,path_prefix,is_dir,level,created_at FROM group_grants`,
			`CREATE TABLE filexnas_org_sync_groups_upgrade (source_key VARCHAR(64) NOT NULL REFERENCES org_sync_state(source_key), group_id BIGINT PRIMARY KEY REFERENCES user_groups(id) ON DELETE CASCADE)`,
			`INSERT INTO filexnas_org_sync_groups_upgrade SELECT source_key,group_id FROM org_sync_groups`,
			`DROP TABLE org_sync_groups`,
			`ALTER TABLE filexnas_org_sync_groups_upgrade RENAME TO org_sync_groups`,
			`DROP TABLE group_grants`, `DROP TABLE group_memberships`, `DROP TABLE filexnas_legacy_groups`,
		}
		for _, q := range statements {
			if _, err = tx.ExecContext(ctx, q); err != nil {
				return fmt.Errorf("migrate groups: %w", err)
			}
		}
		rows, e := tx.QueryContext(ctx, `SELECT group_id,external_id FROM filexnas_group_metadata WHERE source='casdoor'`)
		if e != nil {
			return e
		}
		type directoryGroup struct {
			id       int64
			external string
		}
		var dirs []directoryGroup
		for rows.Next() {
			var d directoryGroup
			if e = rows.Scan(&d.id, &d.external); e != nil {
				rows.Close()
				return e
			}
			dirs = append(dirs, d)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return e
		}
		for _, d := range dirs {
			q := `UPDATE user_groups SET directory_id=?,directory_name=name WHERE id=?`
			if drv.Name() == "postgres" {
				q = DollarPlaceholders(q)
			}
			if _, err = tx.ExecContext(ctx, q, "casdoor:"+d.external, d.id); err != nil {
				return err
			}
		}
		if drv.Name() == "postgres" {
			for _, table := range []string{"user_groups", "group_file_grants"} {
				if _, err = tx.ExecContext(ctx, `SELECT setval(pg_get_serial_sequence('`+table+`','id'), COALESCE(MAX(id),1), MAX(id) IS NOT NULL) FROM `+table); err != nil {
					return err
				}
			}
		}
	}
	// Retained for audit only; live binding and unlinking use upstream users fields.
	if _, err = tx.ExecContext(ctx, `ALTER TABLE external_identities RENAME TO filexnas_legacy_identities`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO filexnas_db_version(version_id,is_applied) VALUES(47,TRUE)`); err != nil {
		return err
	}
	return tx.Commit()
}

// Refuse multiple legacy identities before renaming tables or running any
// upstream schema changes. Upstream owns one binding per account.
func preflightFilexnasIdentities(ctx context.Context, drv Driver, conn *sql.DB) error {
	exists, err := migrationTableExists(ctx, conn, drv.Name(), "external_identities")
	if err != nil || !exists {
		return err
	}
	var ambiguous int
	if err = conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT user_id FROM external_identities GROUP BY user_id HAVING COUNT(*)>1) x`).Scan(&ambiguous); err != nil {
		return err
	}
	if ambiguous > 0 {
		return fmt.Errorf("migrate: %d accounts have multiple SSO bindings; reconcile on a backup before upgrading", ambiguous)
	}
	hasIssuer, err := migrationHasColumn(ctx, conn, "users", "oidc_issuer")
	if err != nil {
		return err
	}
	if hasIssuer {
		if err = conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM external_identities e JOIN users u ON u.id=e.user_id WHERE COALESCE(u.oidc_issuer,'')<>'' AND (u.oidc_issuer<>e.issuer OR COALESCE(u.oidc_subject,'')<>e.subject)`).Scan(&ambiguous); err != nil {
			return err
		}
		if ambiguous > 0 {
			return fmt.Errorf("migrate: conflicting upstream and legacy SSO bindings; inspect a backup before upgrading")
		}
	}
	return nil
}
