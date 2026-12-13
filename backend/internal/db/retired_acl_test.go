package db_test

import (
	"context"
	"testing"

	"github.com/brf-tech/filex/backend/internal/acl"
	"github.com/brf-tech/filex/backend/internal/db"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/stretchr/testify/require"
)

// A database that ran the granular-ACL experiment must still open without a
// schema downgrade. Its archived policy documents must neither replace legacy
// grants nor make those grants read-only after the product decision changed.
func TestRetiredACLDocumentsPreserveOriginalGrants(t *testing.T) {
	conn, drv := openMigrated(t, engines()[0])
	ctx := context.Background()
	s := drv.NewStore(conn)
	admin, err := s.CreateUser(ctx, "restore-admin@test", "", "admin", "en", "")
	require.NoError(t, err)
	member, err := s.CreateUser(ctx, "restore-member@test", "", "user", "en", "")
	require.NoError(t, err)
	st, err := s.CreateStorage(ctx, &model.Storage{Name: "original", Driver: "local", MountPath: "/", Enabled: true, RBACEnabled: true, SyncMode: model.SyncModePoll})
	require.NoError(t, err)
	_, err = s.CreateFileGrant(ctx, &model.FileGrant{StorageID: st.ID, UserID: member.ID, PathPrefix: "", IsDir: true, Level: "viewer"})
	require.NoError(t, err)
	// Empty granular policies would deny this member if still consulted.
	_, err = conn.ExecContext(ctx, `INSERT INTO acl_active(storage_id, revision, policies_json, blocked) VALUES (?,1,'[]',FALSE)`, st.ID)
	require.NoError(t, err)
	_, err = conn.ExecContext(ctx, `INSERT INTO acl_drafts(storage_id, revision, policies_json) VALUES (?,1,'[]')`, st.ID)
	require.NoError(t, err)
	require.NoError(t, db.Migrate(ctx, drv, conn), "existing version 44 database remains supported")
	set, err := acl.New(s).LoadSet(ctx, member, st)
	require.NoError(t, err)
	require.Equal(t, acl.LevelViewer, set.Effective("report.txt"))
	group, err := s.CreateGroup(ctx, &model.Group{Name: "Department", ProviderID: admin.ProviderID})
	require.NoError(t, err)
	require.NoError(t, s.AddGroupMember(ctx, group.ID, member.ID))
	grant, err := s.CreateGroupFileGrant(ctx, &model.FileGrant{GroupID: group.ID, StorageID: st.ID, PathPrefix: "", IsDir: true, Level: "editor"})
	require.NoError(t, err)
	set, err = acl.New(s).LoadSet(ctx, member, st)
	require.NoError(t, err)
	require.Equal(t, acl.LevelEditor, set.Effective("report.txt"))
	require.NoError(t, s.DeleteGroupFileGrant(ctx, grant.ID))
	set, err = acl.New(s).LoadSet(ctx, member, st)
	require.NoError(t, err)
	require.Equal(t, acl.LevelViewer, set.Effective("report.txt"), "original personal grant survives")
	var document string
	require.NoError(t, conn.QueryRowContext(ctx, `SELECT policies_json FROM acl_active WHERE storage_id=?`, st.ID).Scan(&document))
	require.Equal(t, "[]", document, "historical policy data is retained, not deleted or reinterpreted")
}
