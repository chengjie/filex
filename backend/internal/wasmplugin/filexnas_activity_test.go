package wasmplugin

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/brf-tech/filex/backend/internal/confine"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/brf-tech/filex/backend/internal/tenant"
	"github.com/brf-tech/filex/backend/pkg/pluginkit/wire"
	"github.com/stretchr/testify/require"
)

func TestActivity_LivePermissionsAndSafeProjection(t *testing.T) {
	h := newBareHarness(t, nil)
	ctx := context.Background()
	db := h.reg.opts.Store
	reader, err := db.CreateUser(ctx, "reader@local.test", "unused", model.RoleUser, "en", "UTC")
	require.NoError(t, err)
	writer, err := db.CreateUser(ctx, "writer@local.test", "unused", model.RoleUser, "en", "UTC")
	require.NoError(t, err)
	require.NoError(t, db.UpdateUserDisplayName(ctx, writer.ID, "张三"))
	h.st.RBACEnabled = true
	require.NoError(t, db.UpdateStorage(ctx, h.st))
	grant, err := db.CreateFileGrant(ctx, &model.FileGrant{StorageID: h.st.ID, PathPrefix: "design", IsDir: true, UserID: reader.ID, Level: model.GrantViewer})
	require.NoError(t, err)
	seed := func(event, rel, e2e string) int64 {
		meta, e := json.Marshal(map[string]any{"node": map[string]any{"storage_id": h.st.ID, "path": rel}, "actor": map[string]any{"id": writer.ID, "email": "never-return@test"}, "e2e_root": e2e, "token": "secret-must-not-leak"})
		require.NoError(t, e)
		id, e := db.InsertNotification(ctx, &model.NotificationInput{Event: event, Severity: "info", Title: "private", Body: "secret-must-not-leak", MetaJSON: meta, UserID: &writer.ID})
		require.NoError(t, e)
		return id
	}
	seed("file.uploaded", "design/a.txt", "")
	seed("file.updated", "design/b.txt", "")
	seed("file.uploaded", "private/hidden.txt", "")
	seed("file.uploaded", "design/.versions/internal", "")
	seed("file.uploaded", "design/ciphertext", "main://design")
	seed("file.deleted", "design/deleted.txt", "")
	seed("file.uploaded", "design/../private/bad.txt", "")
	p := &Installed{Grants: Grants{PermActivityRead: true}}
	s := &Scope{reg: h.reg, plugin: p, actor: reader}
	list := func(ctx context.Context, q wire.ActivityQuery) wire.ActivityPage {
		b, e := json.Marshal(q)
		require.NoError(t, e)
		out, e := hfActivityList(ctx, s, b)
		require.NoError(t, e)
		return out.(wire.ActivityPage)
	}
	page := list(ctx, wire.ActivityQuery{})
	require.Len(t, page.Items, 2)
	require.Equal(t, "张三", page.Items[0].Actor)
	require.Equal(t, "main://design", page.Items[0].Folder)
	raw, _ := json.Marshal(page)
	for _, secret := range []string{"never-return", "secret-must-not-leak", "hidden.txt", "ciphertext", "deleted.txt", "internal"} {
		require.NotContains(t, string(raw), secret)
	}
	page = list(ctx, wire.ActivityQuery{Limit: 1})
	require.NotZero(t, page.BeforeID)
	older := list(ctx, wire.ActivityQuery{Limit: 1, BeforeID: page.BeforeID})
	require.Len(t, older.Items, 1)
	require.NotEqual(t, page.Items[0].ID, older.Items[0].ID)
	require.Zero(t, older.BeforeID)
	require.Len(t, list(ctx, wire.ActivityQuery{Search: "张三"}).Items, 2)
	require.Empty(t, list(ctx, wire.ActivityQuery{Search: "private"}).Items)
	s.root = confine.Root{Adapter: "main", Rel: "private"}
	s.rooted = true
	require.Empty(t, list(ctx, wire.ActivityQuery{}).Items)
	s.rooted = false
	require.Empty(t, list(tenant.WithScope(ctx, &tenant.Scope{StorageIDs: []int64{h.st.ID + 1}}), wire.ActivityQuery{}).Items)
	require.NoError(t, db.DeleteFileGrant(ctx, grant.ID))
	require.Empty(t, list(ctx, wire.ActivityQuery{}).Items, "revocation hides history on the next call")
	group, err := db.CreateGroup(ctx, &model.Group{Name: "Design team"})
	require.NoError(t, err)
	_, err = db.CreateGroupFileGrant(ctx, &model.FileGrant{StorageID: h.st.ID, PathPrefix: "design", IsDir: true, GroupID: group.ID, Level: model.GrantViewer})
	require.NoError(t, err)
	require.NoError(t, db.AddGroupMember(ctx, group.ID, reader.ID))
	require.Len(t, list(ctx, wire.ActivityQuery{}).Items, 2, "manual group grants are reused")
	require.NoError(t, db.SetFilexnasGroupEnabled(ctx, group.ID, false))
	require.Empty(t, list(ctx, wire.ActivityQuery{}).Items, "disabled group grants no longer apply")
	require.NoError(t, db.SetFilexnasGroupEnabled(ctx, group.ID, true))
	require.Len(t, list(ctx, wire.ActivityQuery{}).Items, 2)
	require.NoError(t, db.RemoveGroupMember(ctx, group.ID, reader.ID))
	require.Empty(t, list(ctx, wire.ActivityQuery{}).Items)
	h.st.RBACEnabled = false
	require.NoError(t, db.UpdateStorage(ctx, h.st))
	require.Len(t, list(ctx, wire.ActivityQuery{}).Items, 3, "original RBAC-off semantics remain")
	s.system = true
	_, err = hfActivityList(ctx, s, json.RawMessage(`{}`))
	require.Error(t, err)
	s.system = false
	s.actor = nil
	_, err = hfActivityList(ctx, s, json.RawMessage(`{}`))
	require.Error(t, err)
	s.actor = reader
	p.Grants = Grants{}
	_, err = hfActivityList(ctx, s, json.RawMessage(`{}`))
	require.Error(t, err)
}

func TestActivity_AppInstallAndWasmRoundTrip(t *testing.T) {
	filename := os.Getenv("FILEXNAS_TEAM_ACTIVITY_WASM")
	if filename == "" {
		t.Skip("build the team activity app and set FILEXNAS_TEAM_ACTIVITY_WASM")
	}
	h := newBareHarness(t, nil)
	manifest, err := os.ReadFile("../../filexnas-apps/team-activity/filex-app.json")
	require.NoError(t, err)
	wasm, err := os.ReadFile(filename)
	require.NoError(t, err)
	ui, err := os.ReadFile(os.Getenv("FILEXNAS_TEAM_ACTIVITY_UI"))
	require.NoError(t, err)
	_, _, err = h.reg.Install(context.Background(), &InstallInput{Manifest: manifest, Wasm: bytes.NewReader(wasm), UI: bytes.NewReader(ui), Source: "upload", Granted: []string{"activity:read", "files:read", "ui"}, Lang: "en"})
	require.NoError(t, err)
	u, err := h.reg.opts.Store.CreateUser(context.Background(), "appreader@local.test", "unused", model.RoleUser, "zh", "Asia/Shanghai")
	require.NoError(t, err)
	surface, err := h.reg.ViewEvent(context.Background(), "filexnas-team-activity", "feed", 0, nil, u, "zh", wire.ViewEventInput{Event: "open"})
	require.NoError(t, err)
	require.Equal(t, "团队动态", surface.Title["zh"])
	require.NotEmpty(t, surface.Nodes)
	result, err := h.reg.UICall(context.Background(), "filexnas-team-activity", "feed", 0, nil, u, "zh", "feed", json.RawMessage(`{"event":"open"}`))
	require.NoError(t, err)
	require.Contains(t, string(result), "团队动态")
	_, err = h.reg.UICall(context.Background(), "filexnas-team-activity", "feed", 0, nil, nil, "zh", "feed", json.RawMessage(`{"event":"open"}`))
	require.Error(t, err, "anonymous UI calls cannot read activity")

	_, err = h.reg.ViewEvent(context.Background(), "filexnas-team-activity", "feed", 0, nil, nil, "zh", wire.ViewEventInput{Event: "open"})
	require.Error(t, err, "anonymous callers cannot read activity")
}
