package orgsync

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func ptr(v bool) *bool { return &v }
func fixture() Snapshot {
	return Snapshot{Users: []User{{Owner: "company", Name: "alice", ID: "stable-id", DisplayName: "王同学", Forbidden: ptr(false), Deleted: ptr(false), Groups: []string{"company/department"}}}, Groups: []Group{{Owner: "company", Name: "department", DisplayName: "部门", Enabled: ptr(true)}}}
}
func TestCasdoorSnapshotAndFailureProtection(t *testing.T) {
	for _, mode := range []string{"ok", "denied", "malformed", "null", "empty", "missing_flags", "missing_memberships", "foreign", "missing_group", "changing", "redirect", "duplicate", "truncated"} {
		t.Run(mode, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				id, secret, ok := r.BasicAuth()
				require.True(t, ok)
				require.Equal(t, "client", id)
				require.Equal(t, "sensitive-secret", secret)
				require.Equal(t, "company", r.URL.Query().Get("owner"))
				require.NotContains(t, r.URL.RawQuery, "secret")
				require.Empty(t, r.URL.Query().Get("p"))
				snap := fixture()
				switch mode {
				case "denied":
					w.WriteHeader(403)
					w.Write([]byte("sensitive-secret"))
					return
				case "redirect":
					http.Redirect(w, r, "https://example.invalid/secret", 302)
					return
				case "malformed":
					w.Write([]byte("oops sensitive-secret"))
					return
				case "null":
					w.Write([]byte(`{"status":"ok","data":null}`))
					return
				case "empty":
					snap.Users = nil
				case "missing_memberships":
					w.Write([]byte(`{"status":"ok","data":[{"owner":"company","name":"alice","id":"stable-id","displayName":"Alice","isForbidden":false,"isDeleted":false}]}`))
					return
				case "missing_flags":
					snap.Users[0].Forbidden = nil
				case "foreign":
					snap.Users[0].Owner = "another"
				case "missing_group":
					snap.Groups = nil
				case "duplicate":
					snap.Users = append(snap.Users, snap.Users[0])
				case "changing":
					if hits.Load() > 2 {
						snap.Users[0].DisplayName = "changed"
					}
				case "truncated":
					w.Write([]byte(`{"status":"ok","data":[`))
					return
				}
				var data any = snap.Users
				if strings.HasSuffix(r.URL.Path, "get-groups") {
					data = snap.Groups
				}
				json.NewEncoder(w).Encode(map[string]any{"status": "ok", "data": data})
			}))
			defer srv.Close()
			c := NewCasdoor(Config{Issuer: srv.URL, Organization: "company", ClientID: "client", ClientSecret: "sensitive-secret"})
			c.Client.Transport = srv.Client().Transport
			s, err := c.Fetch(context.Background())
			if mode == "ok" {
				require.NoError(t, err)
				require.Len(t, s.Users, 1)
				require.EqualValues(t, 4, hits.Load())
			} else {
				require.Error(t, err)
				require.NotContains(t, err.Error(), "sensitive-secret")
			}
		})
	}
}
func TestConfigPrivateAndValidated(t *testing.T) {
	c := Config{Issuer: "https://id.example.test", Organization: "company", ProviderID: 1, ClientID: "client", ClientSecret: "secret", IntervalSeconds: 300}
	require.NoError(t, c.Validate())
	for _, url := range []string{"http://id.test", "https://id.test/", "https://user:pw@id.test", "https://id.test?secret=x"} {
		bad := c
		bad.Issuer = url
		require.Error(t, bad.Validate())
	}
	p := filepath.Join(t.TempDir(), "sync.json")
	b, _ := json.Marshal(c)
	require.NoError(t, os.WriteFile(p, b, 0600))
	_, err := LoadConfig(p)
	require.NoError(t, err)
	require.NoError(t, os.Chmod(p, 0644))
	_, err = LoadConfig(p)
	require.Error(t, err)
}

func TestConcurrentRunRejected(t *testing.T) {
	// Lock boundary is tested without a DB: the second call must not fetch or
	// touch repository state while another invocation owns the run lock.
	s := New(nil, nil)
	s.lock.Lock()
	defer s.lock.Unlock()
	_, err := s.Run(context.Background(), 1)
	require.ErrorIs(t, err, ErrBusy)
}
func TestSourceHonorsDeadline(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	defer srv.Close()
	c := NewCasdoor(Config{Issuer: srv.URL})
	c.Client.Transport = srv.Client().Transport
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := c.Fetch(ctx)
	require.ErrorIs(t, err, ErrUpstream)
}

func TestPrivateCAStillVerifiesServer(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"status": "ok", "data": []any{}})
	}))
	defer srv.Close()
	ca := filepath.Join(t.TempDir(), "ca.pem")
	require.NoError(t, os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}), 0600))
	c := NewCasdoor(Config{Issuer: srv.URL})
	require.NoError(t, c.WithPrivateCA(ca))
	var users []User
	require.NoError(t, c.get(context.Background(), "get-users", &users))
	require.NoError(t, os.WriteFile(ca, []byte("invalid"), 0600))
	require.Error(t, c.WithPrivateCA(ca))
}

func TestConfigRequiresIndependentCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "directory.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"organization":"company","provider_id":1,"interval_seconds":300}`), 0600))
	_, err := LoadConfig(path)
	require.Error(t, err, "short files must not fall back to login credentials")
}

func TestHierarchySnapshotValidation(t *testing.T) {
	for _, mode := range []string{"valid", "organization-root", "self", "cycle", "missing", "foreign", "top-with-parent"} {
		t.Run(mode, func(t *testing.T) {
			snap := fixture()
			parent := "root"
			snap.Groups[0].ParentID = &parent
			snap.Groups = append(snap.Groups, Group{Owner: "company", Name: "root", DisplayName: "Root", Enabled: ptr(true)})
			switch mode {
			case "organization-root":
				name := "company"
				snap.Groups[1].ParentID = &name
				snap.Groups[1].IsTopGroup = true
			case "self":
				parent = "department"
			case "cycle":
				name := "department"
				snap.Groups[1].ParentID = &name
			case "missing":
				parent = "absent"
			case "foreign":
				parent = "another/root"
			case "top-with-parent":
				snap.Groups[0].IsTopGroup = true
			}
			err := snap.Validate("company")
			if mode == "valid" || mode == "organization-root" {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrSnapshot)
			}
		})
	}
}
