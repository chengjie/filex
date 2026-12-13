package db_test

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	fork "github.com/brf-tech/filex/backend/db/migrations/filexnas"
	"github.com/brf-tech/filex/backend/internal/db"
	"github.com/brf-tech/filex/backend/internal/db/oidcstore"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

// Recreate each historical fork schema from its unchanged SQL, not a new
// schema with its version number edited. Upgrade preserves identity and grants.
func TestFilexnasUpgradeSeparatesHistoricalVersions(t *testing.T) {
	for _, version := range []int{42, 43, 44, 45, 46, 68, 69} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			ctx := context.Background()
			drv := db.MustGet("sqlite")
			conn, err := drv.Open(ctx, filepath.Join(t.TempDir(), "old.db"))
			require.NoError(t, err)
			defer conn.Close()
			historical := fstest.MapFS{}
			require.NoError(t, fs.WalkDir(drv.MigrationsFS(), ".", func(name string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() || !strings.HasSuffix(name, ".sql") {
					return nil
				}
				n, _ := strconv.Atoi(strings.Split(name, "_")[0])
				if n > 41 {
					return nil
				}
				b, e := fs.ReadFile(drv.MigrationsFS(), name)
				if e != nil {
					return e
				}
				historical[name] = &fstest.MapFile{Data: b}
				return nil
			}))
			custom, err := fs.Sub(fork.FS, "sqlite")
			require.NoError(t, err)
			require.NoError(t, fs.WalkDir(custom, ".", func(name string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				if d.IsDir() {
					return nil
				}
				b, e := fs.ReadFile(custom, name)
				if e != nil {
					return e
				}
				historical[name] = &fstest.MapFile{Data: b}
				return nil
			}))
			goose.SetBaseFS(historical)
			defer goose.SetBaseFS(nil)
			goose.SetTableName("goose_db_version")
			require.NoError(t, goose.SetDialect(drv.Dialect()))
			historicalVersion := version
			if historicalVersion > 46 {
				historicalVersion = 46
			}
			require.NoError(t, goose.UpToContext(ctx, conn, ".", int64(historicalVersion)))
			if version >= 68 {
				goose.SetTableName("filexnas_db_version")
				_, err = goose.EnsureDBVersionContext(ctx, conn)
				require.NoError(t, err)
				_, err = conn.Exec(`INSERT INTO filexnas_db_version(version_id,is_applied,tstamp) SELECT version_id,is_applied,tstamp FROM goose_db_version WHERE version_id BETWEEN 42 AND 46`)
				require.NoError(t, err)
				_, err = conn.Exec(`DELETE FROM goose_db_version WHERE version_id BETWEEN 42 AND 46`)
				require.NoError(t, err)
				goose.SetTableName("goose_db_version")
				goose.SetBaseFS(drv.MigrationsFS())
				require.NoError(t, goose.UpToContext(ctx, conn, ".", 68))
			}
			_, err = conn.Exec(`INSERT INTO users(id,email,password_hash,role,locale,timezone,provider_id) VALUES(40,'retained@example.test','hash','admin','zh-CN','', (SELECT id FROM providers WHERE slug='default'))`)
			require.NoError(t, err)
			_, err = conn.Exec(`INSERT INTO storages(id,name,driver,mount_path,rbac_enabled) VALUES (900,'retained','local','/',1)`)
			require.NoError(t, err)
			_, err = conn.Exec(`INSERT INTO user_groups(id,provider_id,name,enabled) VALUES(70,(SELECT provider_id FROM users WHERE id=40),'保留的组',TRUE)`)
			require.NoError(t, err)
			_, err = conn.Exec(`INSERT INTO group_memberships(group_id,user_id) VALUES(70,40)`)
			require.NoError(t, err)
			_, err = conn.Exec(`INSERT INTO group_grants(id,group_id,storage_id,path_prefix,is_dir,level) VALUES(80,70,900,'部门',1,'editor')`)
			require.NoError(t, err)
			if version >= 45 {
				key, err := oidcstore.Key("https://issuer.example", "employee")
				require.NoError(t, err)
				_, err = conn.Exec(`INSERT INTO external_identities(identity_key,issuer,subject,user_id) VALUES(?,'https://issuer.example','employee',40)`, key)
				require.NoError(t, err)
			}
			if version >= 68 {
				key, e := oidcstore.Key("https://second.example", "employee")
				require.NoError(t, e)
				_, e = conn.Exec(`INSERT INTO external_identities(identity_key,issuer,subject,user_id) VALUES(?,'https://second.example','employee',40)`, key)
				require.NoError(t, e)
				require.ErrorContains(t, db.Migrate(ctx, drv, conn), "multiple SSO bindings")
				var before int
				require.NoError(t, conn.QueryRow(`SELECT MAX(version_id) FROM goose_db_version`).Scan(&before))
				require.Equal(t, 68, before, "preflight refuses before upstream changes")
				_, e = conn.Exec(`SELECT enabled FROM user_groups WHERE id=70`)
				require.NoError(t, e, "legacy group table has not been renamed")
				_, e = conn.Exec(`DELETE FROM external_identities WHERE identity_key=?`, key)
				require.NoError(t, e)
			}
			if version == 69 {
				// Simulate a process interruption after the rename and upstream
				// migration, before the final fork import commits.
				_, err = conn.Exec(`ALTER TABLE user_groups RENAME TO filexnas_legacy_groups`)
				require.NoError(t, err)
				goose.SetBaseFS(drv.MigrationsFS())
				require.NoError(t, goose.UpContext(ctx, conn, "."))
				_, err = conn.Exec(`UPDATE users SET oidc_issuer='https://different.example',oidc_subject='different' WHERE id=40`)
				require.NoError(t, err)
				require.ErrorContains(t, db.Migrate(ctx, drv, conn), "conflicting upstream and legacy")
				_, err = conn.Exec(`SELECT id FROM filexnas_legacy_groups WHERE id=70`)
				require.NoError(t, err, "conflicting identities do not consume the legacy groups")
				_, err = conn.Exec(`UPDATE users SET oidc_issuer=NULL,oidc_subject=NULL WHERE id=40`)
				require.NoError(t, err)
			}
			require.NoError(t, db.Migrate(ctx, drv, conn))
			require.NoError(t, db.Migrate(ctx, drv, conn), "restart is idempotent")
			s := drv.NewStore(conn)
			retained, err := s.GetUser(ctx, 40)
			require.NoError(t, err)
			require.Equal(t, "retained@example.test", retained.Email)
			members, err := s.ListGroupMembers(ctx, 70)
			require.NoError(t, err)
			require.Len(t, members, 1)
			var level string
			require.NoError(t, conn.QueryRow(`SELECT level FROM group_file_grants WHERE id=?`, 80).Scan(&level))
			require.Equal(t, "editor", level)
			if version >= 45 {
				id, created, err := s.ResolveOIDCUser(ctx, "https://issuer.example", "employee", 0, "Name", model.RoleUser)
				require.NoError(t, err)
				require.False(t, created)
				require.Equal(t, int64(40), id)
			}
			var upstreamVersion, forkVersion int
			require.NoError(t, conn.QueryRow(`SELECT MAX(version_id) FROM goose_db_version`).Scan(&upstreamVersion))
			require.NoError(t, conn.QueryRow(`SELECT MAX(version_id) FROM filexnas_db_version`).Scan(&forkVersion))
			require.Equal(t, 146, upstreamVersion)
			require.Equal(t, 49, forkVersion)
			_, err = conn.Exec(`SELECT id FROM app_plugins LIMIT 1`)
			require.NoError(t, err)
		})
	}
}

// A stock upstream database may also adopt the fork; applying optional-email
// migrations must preserve existing upstream references and session data.
func TestFilexnasAdoptsUpstreamDatabase(t *testing.T) {
	ctx := context.Background()
	drv := db.MustGet("sqlite")
	conn, err := drv.Open(ctx, filepath.Join(t.TempDir(), "stock.db"))
	require.NoError(t, err)
	defer conn.Close()
	goose.SetTableName("goose_db_version")
	goose.SetBaseFS(drv.MigrationsFS())
	defer goose.SetBaseFS(nil)
	require.NoError(t, goose.SetDialect(drv.Dialect()))
	require.NoError(t, goose.UpContext(ctx, conn, "."))
	s := drv.NewStore(conn)
	user, err := s.CreateUser(ctx, "stock@example.test", "hash", "user", "en", "UTC")
	require.NoError(t, err)
	_, err = conn.Exec(`INSERT INTO sessions(user_id,token,expires_at,id_token) VALUES (?, 'test-session', '2030-01-01', 'test-id-token')`, user.ID)
	require.NoError(t, err)
	require.NoError(t, db.Migrate(ctx, drv, conn))
	require.NoError(t, db.Migrate(ctx, drv, conn))
	retained, err := s.GetUser(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, user.Email, retained.Email)
	var idToken string
	require.NoError(t, conn.QueryRow(`SELECT id_token FROM sessions WHERE token='test-session'`).Scan(&idToken))
	require.Equal(t, "test-id-token", idToken)
	rows, err := conn.Query(`PRAGMA foreign_key_check`)
	require.NoError(t, err)
	defer rows.Close()
	require.False(t, rows.Next(), "references survive users-table rebuild")
}

// Exercise the historical 133/48, 135/48 and current NAS 140/49 schemas, including an existing link and the
// fork's hierarchy. The upgrade must backfill the link without changing grants.
func TestFilexnasUpgradeTo146PreservesHierarchyAndLinks(t *testing.T) {
	for _, version := range []int64{133, 135, 139, 140} {
		t.Run(fmt.Sprint(version), func(t *testing.T) { checkFilexnasUpgradeTo146(t, version) })
	}
}

func checkFilexnasUpgradeTo146(t *testing.T, baseline int64) {
	ctx := context.Background()
	drv := db.MustGet("sqlite")
	conn, err := drv.Open(ctx, filepath.Join(t.TempDir(), "baseline.db"))
	require.NoError(t, err)
	defer conn.Close()
	// Apply the fork's supported schema, then undo only upstream 134 through 146
	// through their real down migrations to recreate the deployed schema.
	require.NoError(t, db.Migrate(ctx, drv, conn))
	goose.SetTableName("goose_db_version")
	goose.SetBaseFS(drv.MigrationsFS())
	defer goose.SetBaseFS(nil)
	require.NoError(t, goose.DownToContext(ctx, conn, ".", baseline))

	custom, err := fs.Sub(fork.FS, "sqlite")
	require.NoError(t, err)
	goose.SetBaseFS(custom)
	goose.SetTableName("filexnas_db_version")
	defer goose.SetTableName("goose_db_version")
	if baseline < 139 {
		require.NoError(t, goose.DownToContext(ctx, conn, ".", 48))
		goose.SetTableName("goose_db_version")
		// The deployed fork may carry the BIGINT form created by the old bridge.
		_, err = conn.Exec(`DROP TABLE org_sync_groups`)
		require.NoError(t, err)
		_, err = conn.Exec(`CREATE TABLE org_sync_groups (source_key VARCHAR(64) NOT NULL REFERENCES org_sync_state(source_key), group_id BIGINT PRIMARY KEY REFERENCES user_groups(id) ON DELETE CASCADE)`)
		require.NoError(t, err)
	}

	goose.SetTableName("goose_db_version")

	for _, statement := range []string{
		`INSERT INTO users(id,email,password_hash,role,locale,timezone,provider_id) VALUES(40,'upgrade@example.test','hash','user','zh','',(SELECT id FROM providers WHERE slug='default'))`,
		`INSERT INTO storages(id,name,driver,mount_path,rbac_enabled) VALUES(900,'upgrade','local','/',1)`,
		`INSERT INTO provider_storages(provider_id,storage_id) SELECT provider_id,900 FROM users WHERE id=40`,
		`INSERT INTO nodes(id,storage_id,name,path,path_hash,type) VALUES(901,900,'doc.txt','/doc.txt','upgrade-node','file')`,
		`INSERT INTO shares(id,node_id,token,created_by) VALUES(902,901,'upgrade-link',40)`,
		`INSERT INTO user_groups(id,provider_id,name) SELECT 70,provider_id,'Parent' FROM users WHERE id=40`,
		`INSERT INTO user_groups(id,provider_id,name) SELECT 71,provider_id,'Child' FROM users WHERE id=40`,
		`INSERT INTO user_group_members(group_id,user_id) VALUES(71,40)`,
		`INSERT INTO org_sync_state(source_key,provider_id,status_json) SELECT 'upgrade-source',provider_id,'{}' FROM users WHERE id=40`,
		`INSERT INTO org_sync_groups(source_key,group_id) VALUES('upgrade-source',71)`,
		`INSERT INTO filexnas_group_hierarchy(group_id,parent_group_id,source_key) VALUES(71,70,'upgrade-source')`,
		`INSERT INTO group_file_grants(id,group_id,storage_id,path_prefix,is_dir,level) VALUES(80,70,900,'/',1,'editor')`,
	} {
		_, err := conn.ExecContext(ctx, statement)
		require.NoError(t, err, statement)
	}
	if baseline >= 135 {
		_, err = conn.Exec(`UPDATE shares SET tenant_id=(SELECT provider_id FROM users WHERE id=40) WHERE id=902`)
		require.NoError(t, err)
	}
	require.NoError(t, db.Migrate(ctx, drv, conn))
	require.NoError(t, db.Migrate(ctx, drv, conn), "restart must be idempotent")
	var upstream, local, parent, tenant, expectedTenant, members int
	var grant, locale, source string
	require.NoError(t, conn.QueryRow(`SELECT MAX(version_id) FROM goose_db_version`).Scan(&upstream))
	require.NoError(t, conn.QueryRow(`SELECT MAX(version_id) FROM filexnas_db_version`).Scan(&local))
	require.Equal(t, 146, upstream)
	require.Equal(t, 49, local)
	require.NoError(t, conn.QueryRow(`SELECT parent_group_id FROM filexnas_group_hierarchy WHERE group_id=71`).Scan(&parent))
	require.Equal(t, 70, parent)
	require.NoError(t, conn.QueryRow(`SELECT level FROM group_file_grants WHERE id=80`).Scan(&grant))
	require.Equal(t, "editor", grant)
	require.NoError(t, conn.QueryRow(`SELECT COUNT(*) FROM user_group_members WHERE group_id=71 AND user_id=40`).Scan(&members))
	require.Equal(t, 1, members)
	require.NoError(t, conn.QueryRow(`SELECT provider_id,locale FROM users WHERE id=40`).Scan(&expectedTenant, &locale))
	require.Equal(t, "zh", locale)
	require.NoError(t, conn.QueryRow(`SELECT tenant_id FROM shares WHERE id=902 AND token='upgrade-link'`).Scan(&tenant))
	require.Equal(t, expectedTenant, tenant)
	require.NoError(t, conn.QueryRow(`SELECT source_key FROM org_sync_groups WHERE group_id=71`).Scan(&source))
	require.Equal(t, "upgrade-source", source)
	_, err = conn.Exec(`INSERT INTO captcha_marks(mark_key,expires_at) VALUES('upgrade-test',1)`)
	require.NoError(t, err)
	rows, err := conn.Query(`PRAGMA foreign_key_check`)
	require.NoError(t, err)
	defer rows.Close()
	require.False(t, rows.Next())
}
