package db_test

import (
	"context"
	"fmt"
	fork "github.com/brf-tech/filex/backend/db/migrations/filexnas"
	"io/fs"
	"sync"
	"testing"
	"time"

	"github.com/brf-tech/filex/backend/internal/acl"
	"github.com/brf-tech/filex/backend/internal/db"
	"github.com/brf-tech/filex/backend/internal/db/oidcstore"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/brf-tech/filex/backend/internal/testutil"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/require"
)

func TestOIDCIdentitiesWithoutEmail(t *testing.T) {
	conn, s := testutil.NewTestDB(t)
	ctx := context.Background()
	first, created, err := s.ResolveOIDCUser(ctx, "https://id.test", "employee-1", 0, "张三", model.RoleUser)
	require.NoError(t, err)
	require.True(t, created)
	u, err := s.GetUser(ctx, first)
	require.NoError(t, err)
	require.Empty(t, u.Email)
	require.NotEmpty(t, u.Username)
	require.Equal(t, "张三", u.DisplayName)
	require.Equal(t, "zh-CN", u.Locale)
	require.Empty(t, u.PasswordHash)
	var createdAt time.Time
	require.NoError(t, conn.QueryRow(`SELECT created_at FROM users WHERE id=?`, u.ID).Scan(&createdAt))
	require.WithinDuration(t, time.Now(), createdAt, 5*time.Second)
	require.NoError(t, s.UpdateUserEmail(ctx, first, "changed@test.invalid"))
	again, created, err := s.ResolveOIDCUser(ctx, "https://id.test", "employee-1", 0, "Renamed", model.RoleAdmin)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, first, again)
	u, err = s.GetUser(ctx, first)
	require.NoError(t, err)
	require.Equal(t, model.RoleUser, u.Role)
	require.Equal(t, "changed@test.invalid", u.Email)
	for _, pair := range [][2]string{{"https://id.test", "employee-2"}, {"https://other.test", "employee-1"}, {"https://id.test", "Employee-1"}} {
		id, _, e := s.ResolveOIDCUser(ctx, pair[0], pair[1], 0, "张三", model.RoleUser)
		require.NoError(t, e)
		require.NotEqual(t, first, id)
	}
	var count int
	require.NoError(t, conn.QueryRow(`SELECT COUNT(*) FROM users WHERE email IS NULL`).Scan(&count))
	require.Equal(t, 3, count)
	_, _, err = s.ResolveOIDCUser(ctx, "https://id.test", "", 0, "", model.RoleUser)
	require.Error(t, err)
	other, err := s.CreateProvider(ctx, &model.Provider{Slug: "other", Name: "Other", Host: "other.test", Enabled: true})
	require.NoError(t, err)
	otherID, created, err := s.ResolveOIDCUser(ctx, "https://id.test", "employee-1", other.ID, "", model.RoleUser)
	require.NoError(t, err)
	require.True(t, created)
	require.NotEqual(t, first, otherID, "canonical identity bindings are isolated by tenant")
	require.NoError(t, s.DeleteUser(ctx, first))
	items, err := s.ListExternalIdentities(ctx, first)
	require.NoError(t, err)
	require.Empty(t, items)
}

func TestOIDCExplicitBindingPreservesExistingAccount(t *testing.T) {
	conn, s := testutil.NewTestDB(t)
	ctx := context.Background()
	u, err := s.CreateUser(ctx, "existing@test.invalid", "hash", model.RoleUser, "en", "")
	require.NoError(t, err)
	actor, err := s.CreateUser(ctx, "admin@test.invalid", "", model.RoleAdmin, "en", "")
	require.NoError(t, err)
	require.NoError(t, s.BindExternalIdentity(ctx, u.ID, "https://id.test", "stable", actor.ID))
	require.NoError(t, s.BindExternalIdentity(ctx, u.ID, "https://id.test", "stable", actor.ID))
	id, created, err := s.ResolveOIDCUser(ctx, "https://id.test", "stable", 0, "new name", model.RoleUser)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, u.ID, id)
	got, err := s.GetUser(ctx, id)
	require.NoError(t, err)
	require.Equal(t, u.Email, got.Email)
	require.Equal(t, u.PasswordHash, got.PasswordHash)
	require.Error(t, s.BindExternalIdentity(ctx, actor.ID, "https://id.test", "stable", actor.ID))
	var n int
	require.NoError(t, conn.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action='identity.bound'`).Scan(&n))
	require.Equal(t, 1, n)
	// Upstream has one binding per account. A second cannot overwrite it.
	require.Error(t, s.BindExternalIdentity(ctx, u.ID, "https://second.test", "another", actor.ID))
	identities, err := s.ListExternalIdentities(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, "https://id.test", identities[0].Issuer)
	// Failing the audit rolls back the binding, rather than leaving unaudited access.
	unbound, err := s.CreateUser(ctx, "unbound@test.invalid", "hash", model.RoleUser, "en", "")
	require.NoError(t, err)
	require.Error(t, s.BindExternalIdentity(ctx, unbound.ID, "https://third.test", "bad-actor", 999999))
	items, err := s.ListExternalIdentities(ctx, unbound.ID)
	require.NoError(t, err)
	require.Empty(t, items)
}

func TestOIDCConcurrentProvisioning(t *testing.T) {
	_, s := testutil.NewTestDB(t)
	ctx := context.Background()
	var wg sync.WaitGroup
	ids := make(chan int64, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, _, err := s.ResolveOIDCUser(ctx, "https://id.test", "same", 0, "Name", model.RoleUser)
			ids <- id
			errs <- err
		}()
	}
	wg.Wait()
	close(ids)
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	var first int64
	for id := range ids {
		if first == 0 {
			first = id
		}
		require.Equal(t, first, id)
	}
	count, err := s.CountUsers(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 1, count)
}

func TestOIDCUpgradePreservesUsersAndReferences(t *testing.T) {
	e := engines()[0]
	ctx := context.Background()
	drv := db.MustGet(e.driver)
	conn, err := drv.Open(ctx, e.fresh(t, ""))
	require.NoError(t, err)
	defer conn.Close()
	goose.SetBaseFS(drv.MigrationsFS())
	defer goose.SetBaseFS(nil)
	require.NoError(t, goose.SetDialect(drv.Dialect()))
	require.NoError(t, goose.UpToContext(ctx, conn, ".", 44))
	_, err = conn.Exec(`INSERT INTO users(id,email,password_hash,role,locale,username,provider_id) VALUES(80,'before@test.invalid','hash','admin','zh-CN','before',(SELECT id FROM providers WHERE slug='default'))`)
	require.NoError(t, err)
	_, err = conn.Exec(`INSERT INTO sessions(user_id,token,expires_at) VALUES(80,'migration-test-session','2030-01-01')`)
	require.NoError(t, err)
	s := drv.NewStore(conn)
	u := &model.User{ID: 80, Email: "before@test.invalid"}
	_, err = conn.Exec(`INSERT INTO users(id,email) VALUES(9999,'deleted@test.invalid'); DELETE FROM users WHERE id=9999`)
	require.NoError(t, err)
	require.NoError(t, db.Migrate(ctx, drv, conn))
	got, err := s.GetUser(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, u.Email, got.Email)
	require.Equal(t, "before", got.Username)
	var count int
	require.NoError(t, conn.QueryRow(`SELECT COUNT(*) FROM sessions WHERE user_id=?`, u.ID).Scan(&count))
	require.Equal(t, 1, count)
	var fk int
	require.NoError(t, conn.QueryRow(`PRAGMA foreign_keys`).Scan(&fk))
	require.Equal(t, 1, fk)
	rows, err := conn.Query(`PRAGMA foreign_key_check`)
	require.NoError(t, err)
	require.False(t, rows.Next())
	require.NoError(t, rows.Close())
	next, err := s.CreateUser(ctx, "next@test.invalid", "", model.RoleUser, "en", "")
	require.NoError(t, err)
	require.Greater(t, next.ID, int64(9999), fmt.Sprint(next.ID))
}

func TestOIDCBindingKeepsPermissionsAcrossEngines(t *testing.T) {
	for _, e := range engines() {
		t.Run(e.name, func(t *testing.T) {
			conn, drv := openMigrated(t, e)
			s := drv.NewStore(conn)
			ctx := context.Background()
			admin, err := s.CreateUser(ctx, "admin@binding.test", "", model.RoleAdmin, "en", "")
			require.NoError(t, err)
			u, err := s.CreateUser(ctx, "user@binding.test", "", model.RoleUser, "en", "")
			require.NoError(t, err)
			st, err := s.CreateStorage(ctx, &model.Storage{Name: "company", Driver: "local", MountPath: "/", SyncMode: model.SyncModePoll, Enabled: true, RBACEnabled: true})
			require.NoError(t, err)
			g, err := s.CreateGroup(ctx, &model.Group{Name: "项目组", ProviderID: u.ProviderID})
			require.NoError(t, err)
			require.NoError(t, s.AddGroupMember(ctx, g.ID, u.ID))
			_, err = s.CreateGroupFileGrant(ctx, &model.FileGrant{GroupID: g.ID, StorageID: st.ID, PathPrefix: "team", IsDir: true, Level: "editor"})
			require.NoError(t, err)
			_, err = s.CreateFileGrant(ctx, &model.FileGrant{StorageID: st.ID, UserID: u.ID, PathPrefix: "personal", IsDir: true, Level: "viewer"})
			require.NoError(t, err)
			require.NoError(t, s.BindExternalIdentity(ctx, u.ID, "https://id.test", "employee", admin.ID))
			id, created, err := s.ResolveOIDCUser(ctx, "https://id.test", "employee", 0, "changed", model.RoleUser)
			require.NoError(t, err)
			require.False(t, created)
			require.Equal(t, u.ID, id)
			set, err := acl.New(s).LoadSet(ctx, u, st)
			require.NoError(t, err)
			require.Equal(t, acl.LevelEditor, set.Effective("team"))
			require.Equal(t, acl.LevelViewer, set.Effective("personal"))
			for _, sub := range []string{"new-a", "new-b"} {
				id, _, err := s.ResolveOIDCUser(ctx, "https://id.test", sub, 0, "无邮箱", model.RoleUser)
				require.NoError(t, err)
				nu, err := s.GetUser(ctx, id)
				require.NoError(t, err)
				require.Empty(t, nu.Email)
			}
		})
	}
}

func TestOIDCSQLiteMigrationRestartAfterSchemaCommit(t *testing.T) {
	ctx := context.Background()
	drv := db.MustGet("sqlite")
	conn, openErr := drv.Open(ctx, engines()[0].fresh(t, ""))
	require.NoError(t, openErr)
	defer conn.Close()
	goose.SetBaseFS(drv.MigrationsFS())
	defer goose.SetBaseFS(nil)
	require.NoError(t, goose.SetDialect(drv.Dialect()))
	// Reproduce the crash at version 45, before any later migration can run.
	require.NoError(t, goose.UpToContext(ctx, conn, ".", 41))
	custom, err := fs.Sub(fork.FS, "sqlite")
	require.NoError(t, err)
	goose.SetBaseFS(custom)
	goose.SetTableName("filexnas_db_version")
	defer goose.SetTableName("goose_db_version")
	require.NoError(t, goose.UpToContext(ctx, conn, ".", 45))
	goose.SetTableName("goose_db_version")
	s := drv.NewStore(conn)
	id := int64(81)
	_, err = conn.Exec(`INSERT INTO users(id,email,role,provider_id,username) VALUES(81,NULL,'user',(SELECT id FROM providers WHERE slug='default'),'retained')`)
	require.NoError(t, err)
	key, err := oidcstore.Key("https://id.test", "retained")
	require.NoError(t, err)
	_, err = conn.Exec(`INSERT INTO external_identities(identity_key,issuer,subject,user_id) VALUES(?,'https://id.test','retained',81)`, key)
	require.NoError(t, err)
	// Emulate a crash after the non-transactional migration's own COMMIT but
	// before goose recorded its version. Restart must retain the new bindings.
	_, err = conn.Exec(`DELETE FROM filexnas_db_version WHERE version_id=45`)
	require.NoError(t, err)
	require.NoError(t, db.Migrate(ctx, db.MustGet("sqlite"), conn))
	again, created, err := s.ResolveOIDCUser(ctx, "https://id.test", "retained", 0, "Name", model.RoleUser)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, id, again)
}
