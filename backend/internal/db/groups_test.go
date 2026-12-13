package db_test

import (
	"context"
	"testing"

	"github.com/brf-tech/filex/backend/internal/acl"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/stretchr/testify/require"
)

func TestGroupsAcrossEngines(t *testing.T) {
	for _, engine := range engines() {
		t.Run(engine.name, func(t *testing.T) {
			conn, drv := openMigrated(t, engine)
			store := drv.NewStore(conn)
			ctx := context.Background()
			admin, err := store.CreateUser(ctx, "admin@group.test", "", "admin", "en", "")
			require.NoError(t, err)
			user, err := store.CreateUser(ctx, "member@group.test", "", "user", "en", "")
			require.NoError(t, err)
			viewer, err := store.CreateUser(ctx, "viewer@group.test", "", "viewer", "en", "")
			require.NoError(t, err)
			st, err := store.CreateStorage(ctx, &model.Storage{Name: "company", Driver: "local", MountPath: "/", SyncMode: model.SyncModePoll, Enabled: true, RBACEnabled: true})
			require.NoError(t, err)
			group, err := store.CreateGroup(ctx, &model.Group{Name: "财务部", ProviderID: admin.ProviderID})
			require.NoError(t, err)
			_, err = store.CreateGroup(ctx, &model.Group{Name: "财务部", ProviderID: admin.ProviderID})
			require.Error(t, err)
			for _, u := range []*model.User{user, viewer} {
				require.NoError(t, store.AddGroupMember(ctx, group.ID, u.ID))
				require.NoError(t, store.AddGroupMember(ctx, group.ID, u.ID))
			}
			members, err := store.ListGroupMembers(ctx, group.ID)
			require.NoError(t, err)
			require.Len(t, members, 2)
			grant, err := store.CreateGroupFileGrant(ctx, &model.FileGrant{GroupID: group.ID, StorageID: st.ID, PathPrefix: "财务", IsDir: true, Level: "editor"})
			require.NoError(t, err)
			same, err := store.CreateGroupFileGrant(ctx, grant)
			require.NoError(t, err)
			require.Equal(t, grant.ID, same.ID)
			resolve := func(u *model.User) *acl.Set {
				s, e := acl.New(store).LoadSet(ctx, u, st)
				require.NoError(t, e)
				return s
			}
			require.Equal(t, acl.LevelEditor, resolve(user).Effective("财务/报表.xlsx"))
			require.Equal(t, acl.LevelViewer, resolve(viewer).Effective("财务/报表.xlsx"))
			require.Equal(t, acl.LevelNone, resolve(user).Effective("研发"))
			require.True(t, resolve(user).CanSee(""))
			personal, err := store.ListFileGrantsByStorageUser(ctx, st.ID, user.ID)
			require.NoError(t, err)
			require.Empty(t, personal, "group grants must not become personal grants")
			_, err = conn.Exec(`INSERT INTO filexnas_group_metadata(group_id,source,enabled) VALUES (?,'manual',FALSE)`, group.ID)
			require.NoError(t, err)
			require.False(t, resolve(user).StorageVisible())
			_, err = conn.Exec(`UPDATE filexnas_group_metadata SET enabled=TRUE WHERE group_id=?`, group.ID)
			require.NoError(t, err)
			group.Name = "财务与审计"
			err = store.UpdateGroup(ctx, group)
			require.NoError(t, err)
			require.Equal(t, acl.LevelEditor, resolve(user).Effective("财务"))
			require.NoError(t, store.RemoveGroupMember(ctx, group.ID, user.ID))
			require.False(t, resolve(user).StorageVisible())
			_, err = store.CreateFileGrant(ctx, &model.FileGrant{StorageID: st.ID, UserID: user.ID, PathPrefix: "财务", IsDir: true, Level: "viewer"})
			require.NoError(t, err)
			require.Equal(t, acl.LevelViewer, resolve(user).Effective("财务"))
			require.NoError(t, store.DeleteGroupFileGrant(ctx, grant.ID))
			require.False(t, resolve(viewer).StorageVisible())
			_, err = store.CreateGroupFileGrant(ctx, grant)
			require.NoError(t, err)
			require.NoError(t, store.DeleteGroup(ctx, group.ID))
			require.False(t, resolve(viewer).StorageVisible())
			members, err = store.ListGroupMembers(ctx, group.ID)
			require.NoError(t, err)
			require.Empty(t, members)
		})
	}
}
