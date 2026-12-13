package db_test

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/brf-tech/filex/backend/internal/orgsync"
	"github.com/stretchr/testify/require"
)

func TestDirectoryManagerIndependentLifecycle(t *testing.T) {
	conn, drv := openMigrated(t, engines()[0])
	store := drv.NewStore(conn)
	ctx := context.Background()
	admin, err := store.CreateUser(ctx, "directory-admin@test", "", "admin", "en", "")
	require.NoError(t, err)
	// Existing login settings must not be consulted or modified.
	require.NoError(t, store.UpsertSetting(ctx, "auth.oidc.client_secret", "unrelated-login-secret"))
	require.NoError(t, store.UpsertSetting(ctx, "auth.oidc.enabled", "false"))
	fixture := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, secret, ok := r.BasicAuth()
		if !ok || id != "directory-app" || secret != "directory-secret" {
			w.WriteHeader(403)
			return
		}
		snap := orgFixture()
		var data any = snap.Users
		if strings.HasSuffix(r.URL.Path, "get-groups") {
			data = snap.Groups
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "data": data})
	}))
	defer fixture.Close()
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: fixture.Certificate().Raw}), 0600))
	m, err := orgsync.NewManager(ctx, conn, engines()[0].name, store, "test-encryption-key", caFile, nil)
	require.NoError(t, err)
	cfg, err := m.Configuration(ctx)
	require.NoError(t, err)
	require.Empty(t, cfg.Issuer)
	require.Empty(t, cfg.ClientID)
	require.False(t, cfg.SecretConfigured)
	form := orgsync.Form{Issuer: fixture.URL, ClientID: "directory-app", ClientSecret: "directory-secret", Organization: "company", ProviderID: *admin.ProviderID, IntervalSeconds: 300}
	preview, err := m.Test(ctx, form)
	require.NoError(t, err)
	require.Equal(t, 1, preview.Users)
	require.Equal(t, 2, preview.Groups)
	var bindings int
	require.NoError(t, conn.QueryRow("SELECT COUNT(*) FROM org_sync_state").Scan(&bindings))
	require.Zero(t, bindings)
	users, err := store.ListUsers(ctx)
	require.NoError(t, err)
	require.Len(t, users, 1)
	require.NoError(t, m.Save(ctx, form))
	settings, err := store.ListSettings(ctx)
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(settings[orgsync.SettingsKey], "enc:v1:"))
	require.NotContains(t, settings[orgsync.SettingsKey], "directory-secret")
	require.Equal(t, "unrelated-login-secret", settings["auth.oidc.client_secret"])
	cfg, err = m.Configuration(ctx)
	require.NoError(t, err)
	require.True(t, cfg.SecretConfigured)
	wire, err := json.Marshal(cfg)
	require.NoError(t, err)
	require.NotContains(t, string(wire), "directory-secret")
	require.NotContains(t, string(wire), "client_secret")
	// Blank retains the same application's credential, including across restart.
	form.ClientSecret = ""
	form.Enabled = true
	require.NoError(t, m.Save(ctx, form))
	m, err = orgsync.NewManager(ctx, conn, engines()[0].name, store, "test-encryption-key", caFile, nil)
	require.NoError(t, err)
	changed := form
	changed.Issuer = "https://another.test"
	require.ErrorIs(t, m.Save(ctx, changed), orgsync.ErrSecret)
	_, err = m.Test(ctx, changed)
	require.ErrorIs(t, err, orgsync.ErrSecret)
	st, err := m.Run(ctx, admin.ID)
	require.NoError(t, err)
	require.Equal(t, "success", st.State)
	require.Equal(t, 1, st.Created)
	changed = form
	changed.Organization = "other"
	require.ErrorIs(t, m.Save(ctx, changed), orgsync.ErrSourceLocked)
	form.Enabled = false
	require.NoError(t, m.Save(ctx, form))
	_, err = m.Run(ctx, admin.ID)
	require.ErrorIs(t, err, orgsync.ErrDisabled)
	m, err = orgsync.NewManager(ctx, conn, engines()[0].name, store, "test-encryption-key", caFile, nil)
	require.NoError(t, err)
	cfg, err = m.Configuration(ctx)
	require.NoError(t, err)
	require.False(t, cfg.Enabled)
	require.True(t, cfg.SourceLocked)
	users, err = store.ListUsers(ctx)
	require.NoError(t, err)
	require.Len(t, users, 2)
	_, err = orgsync.NewManager(ctx, conn, engines()[0].name, store, "wrong-key", caFile, nil)
	require.Error(t, err)
}
func TestDirectoryManagerBusyAndEncryptionRequired(t *testing.T) {
	conn, drv := openMigrated(t, engines()[0])
	store := drv.NewStore(conn)
	ctx := context.Background()
	admin, err := store.CreateUser(ctx, "busy-admin@test", "", "admin", "en", "")
	require.NoError(t, err)
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	fixture := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() { close(entered) })
		<-release
		snap := orgFixture()
		var data any = snap.Users
		if strings.HasSuffix(r.URL.Path, "get-groups") {
			data = snap.Groups
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "data": data})
	}))
	defer fixture.Close()
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: fixture.Certificate().Raw}), 0600))
	form := orgsync.Form{Issuer: fixture.URL, ClientID: "directory-app", ClientSecret: "directory-secret", Organization: "company", ProviderID: *admin.ProviderID, IntervalSeconds: 300}
	m, err := orgsync.NewManager(ctx, conn, engines()[0].name, store, "", caFile, nil)
	require.NoError(t, err)
	require.ErrorIs(t, m.Save(ctx, form), orgsync.ErrEncryption)
	done := make(chan error, 1)
	go func() { _, err := m.Test(ctx, form); done <- err }()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("test ended before request: %v", err)
	}
	busyErr := m.Save(ctx, form)
	close(release)
	require.ErrorIs(t, busyErr, orgsync.ErrBusy)
	require.NoError(t, <-done)
}
