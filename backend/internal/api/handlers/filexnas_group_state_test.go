package handlers_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/brf-tech/filex/backend/internal/acl"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/stretchr/testify/require"
)

func TestFilexnasGroupStatePreservesGrantsAndRejectsKeys(t *testing.T) {
	pf := newPermFix(t)
	ctx := context.Background()
	client := pf.AdminA
	gid := newGroup(t, pf, map[string]any{"name": "Retained"})
	require.NoError(t, pf.Store.AddGroupMember(ctx, gid, pf.UserA))
	pf.StA.RBACEnabled = true
	require.NoError(t, pf.Store.UpdateStorage(ctx, pf.StA))
	grant, err := pf.Store.CreateGroupFileGrant(ctx, &model.FileGrant{GroupID: gid, StorageID: pf.StA.ID, PathPrefix: "", IsDir: true, Level: model.GrantEditor})
	require.NoError(t, err)
	endpoint := pf.URL + "/api/admin/groups/" + idStr(gid) + "/filexnas-state"
	status, body := fxJSON(t, "PATCH", endpoint, pf.adminTok, map[string]any{"enabled": false})
	require.Equal(t, http.StatusForbidden, status, body, "API keys cannot change identity/group state")
	status, body = fxJSON(t, "PATCH", endpoint, pf.memberTok, map[string]any{"enabled": false})
	require.Equal(t, http.StatusForbidden, status, body)
	resolve := func() acl.Level {
		u, e := pf.Store.GetUser(ctx, pf.UserA)
		require.NoError(t, e)
		set, e := acl.New(pf.Store).LoadSet(ctx, u, pf.StA)
		require.NoError(t, e)
		return set.Effective("report.txt")
	}
	require.Equal(t, acl.LevelEditor, resolve())
	status, body = sessionJSON(t, client, "PATCH", endpoint, map[string]any{"enabled": false})
	require.Equal(t, http.StatusOK, status, body)
	require.Equal(t, acl.LevelNone, resolve())
	members, err := pf.Store.ListGroupMembers(ctx, gid)
	require.NoError(t, err)
	require.Len(t, members, 1)
	retained, err := pf.Store.GetGroupFileGrant(ctx, grant.ID)
	require.NoError(t, err)
	require.Equal(t, grant.ID, retained.ID)
	_, err = pf.SQL.Exec(`CREATE TRIGGER fail_filexnas_state BEFORE INSERT ON audit_log WHEN NEW.action='group.state' BEGIN SELECT RAISE(ABORT,'audit unavailable'); END`)
	require.NoError(t, err)
	status, body = sessionJSON(t, client, "PATCH", endpoint, map[string]any{"enabled": true})
	require.Equal(t, http.StatusConflict, status, body)
	require.Equal(t, acl.LevelNone, resolve(), "state is rolled back with its audit")
	_, err = pf.SQL.Exec(`DROP TRIGGER fail_filexnas_state`)
	require.NoError(t, err)
	status, body = sessionJSON(t, client, "PATCH", endpoint, map[string]any{"enabled": true})
	require.Equal(t, http.StatusOK, status, body)
	require.Equal(t, acl.LevelEditor, resolve())
	_, err = pf.SQL.Exec(`UPDATE filexnas_group_metadata SET source='casdoor' WHERE group_id=?`, gid)
	require.NoError(t, err)
	status, body = sessionJSON(t, client, "PATCH", endpoint, map[string]any{"enabled": false})
	require.Equal(t, http.StatusConflict, status, body)
	require.Equal(t, acl.LevelEditor, resolve(), "directory-managed state cannot be overwritten by hand")
}
