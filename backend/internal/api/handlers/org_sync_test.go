package handlers_test

import (
	"context"
	"encoding/json"
	"github.com/brf-tech/filex/backend/internal/api"
	"github.com/brf-tech/filex/backend/internal/orgsync"
	"net/http"
	"testing"

	"github.com/brf-tech/filex/backend/internal/testutil"
	"github.com/stretchr/testify/require"
)

func TestOrgSyncAdminAndTokenGates(t *testing.T) {
	srv, admin, store := testutil.NewTestServer(t)
	useProductionAuthChain(t, store)
	email, pw := testutil.SeedAdmin(t, store)
	testutil.LoginAs(t, srv, admin, email, pw)
	status, body := doJSON(t, admin, "GET", srv.URL+"/api/admin/org-sync", nil)
	require.Equal(t, 200, status)
	require.Equal(t, false, body["configured"])
	status, _ = doJSON(t, admin, "POST", srv.URL+"/api/admin/org-sync/run", nil)
	require.Equal(t, 503, status)
	_ = createUser(t, srv.URL, admin, "member@org.test", "MemberPass!1", "user")
	member := freshClient(t)
	testutil.LoginAs(t, srv, member, "member@org.test", "MemberPass!1")
	for _, path := range []string{"/api/admin/org-sync", "/api/admin/org-sync/run"} {
		method := "GET"
		if path == "/api/admin/org-sync/run" {
			method = "POST"
		}
		status, _ = doJSON(t, member, method, srv.URL+path, nil)
		require.Equal(t, 403, status)
	}
	au, err := store.GetUserByEmail(context.Background(), email)
	require.NoError(t, err)
	token := testutil.NewAPIToken(t, store, au.ID, "read")
	req, err := http.NewRequest("POST", srv.URL+"/api/admin/org-sync/run", nil)
	require.NoError(t, err)
	req.Header.Set("X-Filex-Token", token)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, 403, resp.StatusCode)
}
func TestOrgSyncTenantDenied(t *testing.T) {
	srv, client, store := multiTenantServer(t)
	_, email, pw := seedTenant(t, store, "first", "admin@first.org", false)
	testutil.LoginAs(t, srv, client, email, pw)
	status, _ := doJSON(t, client, "GET", srv.URL+"/api/admin/org-sync", nil)
	require.Equal(t, 403, status)
	status, _ = doJSON(t, client, "POST", srv.URL+"/api/admin/org-sync/run", nil)
	require.Equal(t, 403, status)
	for _, entry := range []struct{ method, path string }{{"GET", "/config"}, {"PUT", "/config"}, {"POST", "/test"}} {
		status, _ = doJSON(t, client, entry.method, srv.URL+"/api/admin/org-sync"+entry.path, map[string]any{})
		require.Equal(t, 403, status)
	}
}

// The configuration endpoint never exposes the submitted directory secret.
func TestDirectoryConfigurationAPI(t *testing.T) {
	conn, settings := testutil.NewTestDB(t)
	manager, err := orgsync.NewManager(context.Background(), conn, "sqlite", settings, "test-encryption-key", "", nil)
	require.NoError(t, err)
	srv, admin, store := testutil.NewTestServerWith(t, nil, func(d *api.Deps) { d.OrgSyncManager = manager })
	useProductionAuthChain(t, store)
	email, pw := testutil.SeedAdmin(t, store)
	testutil.LoginAs(t, srv, admin, email, pw)
	status, body := doJSON(t, admin, "GET", srv.URL+"/api/admin/org-sync/config", nil)
	require.Equal(t, 200, status)
	targets := body["targets"].([]interface{})
	require.NotEmpty(t, targets)
	id := targets[0].(map[string]interface{})["id"]
	status, _ = doJSON(t, admin, "PUT", srv.URL+"/api/admin/org-sync/config", map[string]any{
		"issuer": "https://directory.test", "client_id": "directory-app", "client_secret": "private-directory-secret",
		"organization": "company", "provider_id": id, "interval_seconds": 300, "enabled": false,
	})
	require.Equal(t, 200, status)
	status, body = doJSON(t, admin, "GET", srv.URL+"/api/admin/org-sync/config", nil)
	require.Equal(t, 200, status)
	require.Equal(t, true, body["secret_configured"])
	wire, err := json.Marshal(body)
	require.NoError(t, err)
	require.NotContains(t, string(wire), "private-directory-secret")
	status, _ = doJSON(t, admin, "POST", srv.URL+"/api/admin/org-sync/run", nil)
	require.Equal(t, 409, status)
	status, _ = doJSON(t, admin, "PUT", srv.URL+"/api/admin/org-sync/config", map[string]any{"client_secret": "x", "ca_file": "/tmp/disallowed"})
	require.Equal(t, 400, status)
	_ = createUser(t, srv.URL, admin, "directory-member@test", "MemberPass!1", "user")
	member := freshClient(t)
	testutil.LoginAs(t, srv, member, "directory-member@test", "MemberPass!1")
	for _, entry := range []struct{ method, path string }{{"GET", "/config"}, {"PUT", "/config"}, {"POST", "/test"}} {
		status, _ = doJSON(t, member, entry.method, srv.URL+"/api/admin/org-sync"+entry.path, map[string]any{})
		require.Equal(t, 403, status)
	}
}
