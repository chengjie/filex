package db_test

import (
	"context"
	"testing"
	"time"

	"github.com/brf-tech/filex/backend/internal/db"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/brf-tech/filex/backend/internal/orgsync"
	"github.com/stretchr/testify/require"
)

func flag(v bool) *bool { return &v }
func orgFixture() orgsync.Snapshot {
	return orgsync.Snapshot{
		Users:  []orgsync.User{{Owner: "company", Name: "alice", ID: "stable-alice", DisplayName: "小王", Forbidden: flag(false), Deleted: flag(false), Groups: []string{"company/finance"}}},
		Groups: []orgsync.Group{{Owner: "company", Name: "finance", DisplayName: "财务", Enabled: flag(true)}, {Owner: "company", Name: "engineering", DisplayName: "研发", Enabled: flag(true)}},
	}
}
func TestOrganizationSyncAcrossEngines(t *testing.T) {
	for _, engine := range engines() {
		t.Run(engine.name, func(t *testing.T) {
			conn, drv := openMigrated(t, engine)
			store := drv.NewStore(conn)
			ctx := context.Background()
			admin, err := store.CreateUser(ctx, "admin@org.test", "", "admin", "en", "")
			require.NoError(t, err)
			cfg := orgsync.Config{Issuer: "https://id.example.test", Organization: "company", ProviderID: *admin.ProviderID, IntervalSeconds: 300}
			repo := orgsync.NewRepository(conn, engine.name, cfg)
			require.NoError(t, repo.Init(ctx))
			uid, _, err := store.ResolveOIDCUser(ctx, cfg.Issuer, "stable-alice", cfg.ProviderID, "Alice", "user")
			require.NoError(t, err)
			manual, err := store.CreateGroup(ctx, &model.Group{ProviderID: &cfg.ProviderID, Name: "项目组"})
			require.NoError(t, err)
			require.NoError(t, store.AddGroupMember(ctx, manual.ID, uid))
			snap := orgFixture()
			st, err := repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			require.Zero(t, st.Created)
			gs, err := memberGroups(ctx, store, cfg.ProviderID, uid)
			require.NoError(t, err)
			require.Len(t, gs, 2)
			all, err := store.ListGroups(ctx)
			require.NoError(t, err)
			require.Len(t, all, 3)
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			// Rename and transfer without changing the user, group identity or grants.
			snap.Users[0].DisplayName = "王同学"
			snap.Users[0].Groups = []string{"company/engineering"}
			snap.Groups[1].DisplayName = "技术部"
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			user, err := store.GetUser(ctx, uid)
			require.NoError(t, err)
			require.Equal(t, "王同学", user.DisplayName)
			gs, err = memberGroups(ctx, store, cfg.ProviderID, uid)
			require.NoError(t, err)
			require.Len(t, gs, 2)
			names := []string{gs[0].Name, gs[1].Name}
			require.ElementsMatch(t, []string{"项目组", "技术部"}, names)
			// Manual disable must never be reversed by an active source user.
			require.NoError(t, store.SetUserEnabled(ctx, uid, false))
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			user, err = store.GetUser(ctx, uid)
			require.NoError(t, err)
			require.False(t, user.Enabled)
			require.NoError(t, store.SetUserEnabled(ctx, uid, true))
			_, err = store.CreateSession(ctx, uid, "org-session", time.Now().Add(time.Hour), "", "")
			require.NoError(t, err)
			_, err = store.CreateAPIToken(ctx, &model.APIToken{UserID: uid, Label: "desktop", TokenHash: "org-device-token"})
			require.NoError(t, err)
			snap.Users[0].Forbidden = flag(true)
			st, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			require.Equal(t, 1, st.Disabled)
			user, err = store.GetUser(ctx, uid)
			require.NoError(t, err)
			require.False(t, user.Enabled)
			var n int
			require.NoError(t, conn.QueryRow(`SELECT COUNT(*) FROM sessions WHERE token='org-session'`).Scan(&n))
			require.Zero(t, n)
			require.NoError(t, conn.QueryRow(`SELECT COUNT(*) FROM api_tokens WHERE token_hash='org-device-token'`).Scan(&n))
			require.Zero(t, n)
			snap.Users[0].Forbidden = flag(false)
			_, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			user, err = store.GetUser(ctx, uid)
			require.NoError(t, err)
			require.False(t, user.Enabled)
			// Missing members and departments are warnings, not deletion instructions.
			snap.Users[0].ID = "stable-bob"
			snap.Users[0].Name = "bob"
			snap.Users[0].Groups = nil
			snap.Groups = nil
			st, err = repo.Apply(ctx, snap, admin.ID)
			require.NoError(t, err)
			require.Equal(t, "warning", st.State)
			require.Equal(t, 3, st.Missing)
			gs, err = memberGroups(ctx, store, cfg.ProviderID, uid)
			require.NoError(t, err)
			require.Len(t, gs, 2)
			// Invalid/empty fetches cannot touch the previous state.
			_, err = repo.Apply(ctx, orgsync.Snapshot{}, 0)
			require.ErrorIs(t, err, orgsync.ErrSnapshot)
			// Existing OIDC identity still resolves to the same user after sync.
			again, created, err := store.ResolveOIDCUser(ctx, cfg.Issuer, "stable-alice", cfg.ProviderID, "ignored", "user")
			require.NoError(t, err)
			require.False(t, created)
			require.Equal(t, uid, again)
			require.NoError(t, repo.Failure(ctx, "upstream_unavailable"))
			st, err = repo.Status(ctx)
			require.NoError(t, err)
			require.Equal(t, "failed", st.State)
			require.NotEmpty(t, st.LastSuccessAt)
		})
	}
}
func TestOrgSyncAtomicConflictAndAdminProtection(t *testing.T) {
	conn, drv := openMigrated(t, engines()[0])
	store := drv.NewStore(conn)
	ctx := context.Background()
	admin, err := store.CreateUser(ctx, "admin@atomic.test", "", "admin", "en", "")
	require.NoError(t, err)
	cfg := orgsync.Config{Issuer: "https://id.test", Organization: "company", ProviderID: *admin.ProviderID, IntervalSeconds: 300}
	repo := orgsync.NewRepository(conn, "sqlite", cfg)
	require.NoError(t, repo.Init(ctx))
	require.NoError(t, store.BindExternalIdentity(ctx, admin.ID, cfg.Issuer, "stable-alice", admin.ID))
	snap := orgFixture()
	snap.Users[0].Forbidden = flag(true)
	st, err := repo.Apply(ctx, snap, admin.ID)
	require.NoError(t, err)
	require.Equal(t, 1, st.Protected)
	a, err := store.GetUser(ctx, admin.ID)
	require.NoError(t, err)
	require.True(t, a.Enabled)
	// SQL failure after earlier group changes rolls the entire run back.
	snap.Groups[0].DisplayName = "改名前"
	snap.Groups[1].DisplayName = "改名前"
	_, err = repo.Apply(ctx, snap, admin.ID)
	require.Error(t, err)
	gs, err := store.ListGroups(ctx)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"财务", "研发"}, []string{gs[0].Name, gs[1].Name})
	// Audit failure also rolls back new accounts, bindings and all edges.
	_, err = conn.Exec(`CREATE TRIGGER fail_org_audit BEFORE INSERT ON audit_log BEGIN SELECT RAISE(ABORT, 'audit unavailable'); END`)
	require.NoError(t, err)
	snap = orgFixture()
	snap.Users[0].ID = "new-user"
	_, err = repo.Apply(ctx, snap, admin.ID)
	require.Error(t, err)
	var n int
	require.NoError(t, conn.QueryRow(`SELECT COUNT(*) FROM users WHERE oidc_subject='new-user'`).Scan(&n))
	require.Zero(t, n)
	cfg.Organization = "other"
	require.ErrorIs(t, orgsync.NewRepository(conn, "sqlite", cfg).Init(ctx), orgsync.ErrConflict)
}

type directorySource struct {
	snapshot orgsync.Snapshot
	err      error
}

func (s *directorySource) Fetch(context.Context) (orgsync.Snapshot, error) { return s.snapshot, s.err }
func TestOrgSyncServiceFailureRecovery(t *testing.T) {
	conn, drv := openMigrated(t, engines()[0])
	store := drv.NewStore(conn)
	ctx := context.Background()
	admin, err := store.CreateUser(ctx, "admin@service.test", "", "admin", "en", "")
	require.NoError(t, err)
	cfg := orgsync.Config{Issuer: "https://id.test", Organization: "company", ProviderID: *admin.ProviderID, IntervalSeconds: 60}
	repo := orgsync.NewRepository(conn, "sqlite", cfg)
	require.NoError(t, repo.Init(ctx))
	source := &directorySource{snapshot: orgFixture()}
	svc := orgsync.New(repo, source)
	st, err := svc.Run(ctx, admin.ID)
	require.NoError(t, err)
	require.Equal(t, 1, st.Created)
	source.err = orgsync.ErrUpstream
	st, err = svc.Run(ctx, admin.ID)
	require.Error(t, err)
	require.Equal(t, "upstream_unavailable", st.Error)
	groups, err := store.ListGroups(ctx)
	require.NoError(t, err)
	require.Len(t, groups, 2)
	source.err = nil
	st, err = svc.Run(ctx, admin.ID)
	require.NoError(t, err)
	require.Zero(t, st.Created)
	require.Empty(t, st.Error)
	// State persists across a new service instance (process restart).
	st, err = orgsync.New(repo, source).Status(ctx)
	require.NoError(t, err)
	require.Equal(t, "success", st.State)
	require.False(t, st.Running)
}

func memberGroups(ctx context.Context, s db.Store, provider, user int64) ([]*model.Group, error) {
	members, err := s.ListUserGroupMemberships(ctx, user)
	if err != nil {
		return nil, err
	}
	out := []*model.Group{}
	for _, m := range members {
		g, err := s.GetGroup(ctx, m.GroupID)
		if err != nil {
			return nil, err
		}
		if g.ProviderID != nil && *g.ProviderID == provider {
			out = append(out, g)
		}
	}
	return out, nil
}
