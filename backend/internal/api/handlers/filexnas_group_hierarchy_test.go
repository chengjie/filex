package handlers_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/stretchr/testify/require"
)

func TestFilexnasHierarchyAPI(t *testing.T) {
	pf := newPermFix(t)
	ctx := context.Background()
	parent := newGroup(t, pf, map[string]any{"name": "Engineering"})
	child := newGroup(t, pf, map[string]any{"name": "Development"})
	_, err := pf.SQL.Exec(`INSERT INTO org_sync_state(source_key,provider_id,status_json) VALUES('hierarchy-test',?,'{}')`, pf.ProvA)
	require.NoError(t, err)
	_, err = pf.SQL.Exec(`INSERT INTO filexnas_group_hierarchy(group_id,parent_group_id,source_key) VALUES(?,?,'hierarchy-test')`, child, parent)
	require.NoError(t, err)
	statusTree, bodyTree := fxJSON(t, "GET", pf.URL+"/api/files/permissions/groups?tree=1", pf.memberTok, nil)
	require.Equal(t, http.StatusOK, statusTree, bodyTree)
	foundParent := false
	for _, raw := range decode(t, bodyTree)["groups"].([]any) {
		g := raw.(map[string]any)
		if g["id"] == float64(child) {
			require.Equal(t, float64(parent), g["parent_id"])
			foundParent = true
		}
	}
	require.True(t, foundParent)
	require.NoError(t, pf.Store.AddGroupMember(ctx, child, pf.UserA))
	pf.StA.RBACEnabled = true
	require.NoError(t, pf.Store.UpdateStorage(ctx, pf.StA))
	gr, err := pf.Store.CreateGroupFileGrant(ctx, &model.FileGrant{GroupID: parent, StorageID: pf.StA.ID, PathPrefix: "", IsDir: true, Level: "editor"})
	require.NoError(t, err)
	status, body := listing(t, pf, pf.memberTok, "alpha://")
	require.Equal(t, http.StatusOK, status, body)
	require.Contains(t, body, "report.txt")
	status, body = fxMutate(t, pf.URL, pf.memberTok, "newfolder", map[string]any{"path": "alpha://", "name": "InheritedWrite"})
	require.Equal(t, http.StatusOK, status, body)
	status, body = fxJSON(t, "GET", pf.URL+"/api/admin/groups/"+idStr(child), pf.adminTok, nil)
	require.Equal(t, http.StatusOK, status, body)
	detail := decode(t, body)
	require.Equal(t, float64(parent), detail["group"].(map[string]any)["filexnas_parent_id"])
	grants := detail["grants"].([]any)
	require.Len(t, grants, 1)
	require.Equal(t, "Engineering", grants[0].(map[string]any)["inherited_from_name"])
	require.Equal(t, float64(parent), grants[0].(map[string]any)["inherited_from_id"])
	// Listing the group does not turn its ancestor's people into direct members.
	require.Len(t, detail["members"].([]any), 1)
	require.NoError(t, pf.Store.DeleteGroupFileGrant(ctx, gr.ID))
	_, body = listing(t, pf, pf.memberTok, "alpha://")
	require.NotContains(t, body, "report.txt")
	status, body = fxMutate(t, pf.URL, pf.memberTok, "newfolder", map[string]any{"path": "alpha://", "name": "RevokedWrite"})
	require.NotEqual(t, http.StatusOK, status, body)
	// Bad cross-tenant ancestry never exposes grants or source names.
	foreign, err := pf.Store.CreateGroup(ctx, &model.Group{Name: "Foreign", ProviderID: &pf.ProvB})
	require.NoError(t, err)
	_, err = pf.SQL.Exec(`UPDATE filexnas_group_hierarchy SET parent_group_id=? WHERE group_id=?`, foreign.ID, child)
	require.NoError(t, err)
	_, err = pf.Store.CreateGroupFileGrant(ctx, &model.FileGrant{GroupID: foreign.ID, StorageID: pf.StA.ID, PathPrefix: "", IsDir: true, Level: "editor"})
	require.NoError(t, err)
	_, body = listing(t, pf, pf.memberTok, "alpha://")
	require.NotContains(t, body, "report.txt")
	status, body = fxJSON(t, "GET", pf.URL+"/api/admin/groups/"+idStr(child), pf.adminTok, nil)
	require.Equal(t, http.StatusOK, status, body)
	require.NotContains(t, body, "Foreign")
}
