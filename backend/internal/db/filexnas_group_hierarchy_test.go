package db_test

import (
	"context"
	"testing"

	"github.com/brf-tech/filex/backend/internal/acl"
	"github.com/brf-tech/filex/backend/internal/db"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/brf-tech/filex/backend/internal/orgsync"
	"github.com/brf-tech/filex/backend/internal/perm"
	"github.com/stretchr/testify/require"
)

func parentName(s string) *string { return &s }

func TestFilexnasOrganizationInheritance(t *testing.T) {
	for _, engine := range engines() {
		t.Run(engine.name, func(t *testing.T) {
			conn, drv := openMigrated(t, engine)
			store := drv.NewStore(conn)
			ctx := context.Background()
			admin, err := store.CreateUser(ctx, "hierarchy-admin@test", "", "admin", "en", "")
			require.NoError(t, err)
			cfg := orgsync.Config{Issuer: "https://hierarchy.test", Organization: "company", ProviderID: *admin.ProviderID, IntervalSeconds: 300}
			repo := orgsync.NewRepository(conn, engine.name, cfg)
			require.NoError(t, repo.Init(ctx))
			uid, _, err := store.ResolveOIDCUser(ctx, cfg.Issuer, "stable-alice", cfg.ProviderID, "Alice", "user")
			require.NoError(t, err)
			snap := orgFixture()
			// Child appears before its parent. Three levels; sibling is independent.
			snap.Groups[0].ParentID = parentName("engineering")
			snap.Groups[1].ParentID = parentName("company-root")
			snap.Groups = append(snap.Groups, orgsync.Group{Owner: "company", Name: "company-root", DisplayName: "Company", Enabled: flag(true), ParentID: parentName("company"), IsTopGroup: true}, orgsync.Group{Owner: "company", Name: "sales", DisplayName: "Sales", Enabled: flag(true), ParentID: parentName("")})
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			all, err := store.ListGroups(ctx)
			require.NoError(t, err)
			byName := map[string]*model.Group{}
			for _, g := range all {
				byName[g.Name] = g
			}
			child, parent, root, sibling := byName["财务"], byName["研发"], byName["Company"], byName["Sales"]
			require.Equal(t, parent.ID, *child.FilexnasParentID)
			storage, err := store.CreateStorage(ctx, &model.Storage{Name: "hierarchy", Driver: "local", MountPath: "/", SyncMode: model.SyncModePoll, Enabled: true, RBACEnabled: true})
			require.NoError(t, err)
			grant := func(g *model.Group, path, level string) *model.FileGrant {
				gr, e := store.CreateGroupFileGrant(ctx, &model.FileGrant{GroupID: g.ID, StorageID: storage.ID, PathPrefix: path, IsDir: true, Level: level})
				require.NoError(t, e)
				return gr
			}
			pg := grant(parent, "engineering", "editor")
			grant(root, "common", "viewer")
			grant(sibling, "sales", "editor")
			grant(child, "engineering", "viewer") // cannot lower inherited editor
			grant(child, "private", "editor")
			user, err := store.GetUser(ctx, uid)
			require.NoError(t, err)
			resolver := acl.New(store)
			effective := func(path string) acl.Level {
				set, e := resolver.LoadSet(ctx, user, storage)
				require.NoError(t, e)
				return set.Effective(path)
			}
			require.Equal(t, acl.LevelEditor, effective("engineering/report.txt"))
			require.Equal(t, acl.LevelViewer, effective("common/readme.txt"))
			require.Equal(t, acl.LevelNone, effective("sales"))
			viewer, e := store.CreateUser(ctx, "hierarchy-viewer@test", "", "viewer", "en", "")
			require.NoError(t, e)
			require.NoError(t, store.AddGroupMember(ctx, child.ID, viewer.ID))
			viewerSet, e := resolver.LoadSet(ctx, viewer, storage)
			require.NoError(t, e)
			require.Equal(t, acl.LevelViewer, viewerSet.Effective("engineering"))
			// Upstream keeps direct grants for manually retained members of removed directory groups.
			require.NoError(t, store.SetGroupDirectory(ctx, child.ID, child.DirectoryID, child.DirectoryName, model.GroupDirectoryRemoved))
			require.Equal(t, acl.LevelEditor, effective("private"))
			require.Equal(t, acl.LevelViewer, effective("engineering"))
			require.NoError(t, store.SetGroupDirectory(ctx, child.ID, child.DirectoryID, child.DirectoryName, ""))
			direct, err := store.ListUserGroupMemberships(ctx, uid)
			require.NoError(t, err)
			require.Len(t, direct, 1)
			// Parent admin status and custom role never become a descendant's role.
			parent.GivesAdmin = true
			require.NoError(t, store.UpdateGroup(ctx, parent))
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			user, err = store.GetUser(ctx, uid)
			require.NoError(t, err)
			require.False(t, user.IsAdmin())
			role, err := store.CreatePermissionRule(ctx, &model.PermissionRule{Name: "parent-only", Enabled: true, Permissions: perm.ReadOnly.Strings(), ProviderID: parent.ProviderID})
			require.NoError(t, err)
			parent.GivesAdmin = false
			parent.RoleID = &role.ID
			require.NoError(t, store.UpdateGroup(ctx, parent))
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			user, err = store.GetUser(ctx, uid)
			require.NoError(t, err)
			require.Equal(t, model.RoleUser, user.Role)
			permissions, e := perm.NewLoader(store).Load(ctx, user)
			require.NoError(t, e)
			require.Nil(t, permissions.ViaGroup)
			require.NotContains(t, permissions.Rules, role.ID)
			require.Equal(t, acl.LevelEditor, effective("engineering"))
			// Parent member does not gain a child's private grant.
			other, err := store.CreateUser(ctx, "parent-member@test", "", "user", "en", "")
			require.NoError(t, err)
			require.NoError(t, store.AddGroupMember(ctx, parent.ID, other.ID))
			otherSet, err := resolver.LoadSet(ctx, other, storage)
			require.NoError(t, err)
			require.Equal(t, acl.LevelNone, otherSet.Effective("private"))
			// Multiple memberships deduplicate inherited grants.
			require.NoError(t, store.AddGroupMember(ctx, root.ID, uid))
			inherited, err := store.ListGroupFileGrantsByStorageUser(ctx, storage.ID, uid)
			require.NoError(t, err)
			count := 0
			for _, gr := range inherited {
				if gr.GroupID == root.ID {
					count++
				}
			}
			require.Equal(t, 1, count)
			require.NoError(t, store.RemoveGroupMember(ctx, root.ID, uid))
			// Revocation is visible through the same resolver on the next request.
			require.NoError(t, store.DeleteGroupFileGrant(ctx, pg.ID))
			require.Equal(t, acl.LevelViewer, effective("engineering"))
			grant(parent, "engineering", "editor")
			// A disabled intermediate group blocks access through all ancestors.
			snap.Groups[1].Enabled = flag(false)
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			require.Equal(t, acl.LevelViewer, effective("engineering"))
			require.Equal(t, acl.LevelNone, effective("common"))
			snap.Groups[1].Enabled = flag(true)
			// Department move retains ID but changes inherited access.
			snap.Groups[0].ParentID = parentName("sales")
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			require.Equal(t, acl.LevelEditor, effective("sales"))
			require.Equal(t, acl.LevelNone, effective("common"))
			got, err := store.GetGroup(ctx, child.ID)
			require.NoError(t, err)
			require.Equal(t, sibling.ID, *got.FilexnasParentID)
			// Missing fields preserve the old hierarchy; invalid snapshots roll back.
			snap.Groups[0].ParentID = nil
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			require.Equal(t, acl.LevelEditor, effective("sales"))
			snap.Groups[3].ParentID = parentName("finance")
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.ErrorIs(t, err, orgsync.ErrSnapshot)
			require.Equal(t, acl.LevelEditor, effective("sales"))
			snap.Groups[3].ParentID = parentName("")
			snap.Groups[0].ParentID = parentName("")
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			require.Equal(t, acl.LevelNone, effective("sales"))
			// Membership transfer removes the old child's grants.
			snap.Users[0].Groups = []string{"company/sales"}
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			require.Equal(t, acl.LevelNone, effective("private"))
			require.Equal(t, acl.LevelEditor, effective("sales"))
			// Simulate the deployed 47 schema, retaining all upstream rows.
			_, err = conn.Exec(`DROP TABLE filexnas_group_hierarchy`)
			require.NoError(t, err)
			_, err = conn.Exec(`DELETE FROM filexnas_db_version WHERE version_id IN (48,49)`)
			require.NoError(t, err)
			require.NoError(t, db.Migrate(ctx, drv, conn))
			retained, e := store.GetGroup(ctx, child.ID)
			require.NoError(t, e)
			require.Equal(t, child.Name, retained.Name)
			require.NoError(t, db.Migrate(ctx, drv, conn))
		})
	}
}
