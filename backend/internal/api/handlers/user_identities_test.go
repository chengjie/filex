package handlers_test

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/brf-tech/filex/backend/internal/api/handlers"
	"github.com/brf-tech/filex/backend/internal/auth"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/brf-tech/filex/backend/internal/tenant"
	"github.com/brf-tech/filex/backend/internal/testutil"
	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/require"
)

func TestExternalIdentityAdminBinding(t *testing.T) {
	_, s := testutil.NewTestDB(t)
	ctx := context.Background()
	admin, err := s.CreateUser(ctx, "admin@test.invalid", "", model.RoleAdmin, "en", "")
	require.NoError(t, err)
	target, err := s.CreateUser(ctx, "target@test.invalid", "", model.RoleUser, "en", "")
	require.NoError(t, err)
	h := handlers.NewUsers(s)
	request := func(actor *model.User, scope *tenant.Scope, method, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/", strings.NewReader(body))
		c := chi.NewRouteContext()
		c.URLParams.Add("id", strconv.FormatInt(target.ID, 10))
		ctx := context.WithValue(req.Context(), chi.RouteCtxKey, c)
		if actor != nil {
			ctx = auth.WithUser(ctx, actor)
		}
		if scope != nil {
			ctx = tenant.WithScope(ctx, scope)
		}
		w := httptest.NewRecorder()
		h.ExternalIdentities(w, req.WithContext(ctx))
		return w
	}
	body := `{"issuer":"https://id.test","subject":"employee"}`
	require.Equal(t, 403, request(nil, nil, "POST", body).Code)
	require.Equal(t, 403, request(target, nil, "POST", body).Code)
	require.Equal(t, 403, request(admin, &tenant.Scope{ProviderID: 2}, "POST", body).Code)
	require.Equal(t, 400, request(admin, nil, "POST", `{"issuer":"javascript:bad","subject":"x"}`).Code)
	require.Equal(t, 200, request(admin, nil, "POST", body).Code)
	require.Equal(t, 200, request(admin, nil, "POST", body).Code)
	w := request(admin, nil, "GET", "")
	require.Equal(t, 200, w.Code)
	var items []model.ExternalIdentity
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &items))
	require.Len(t, items, 1)
	id, created, err := s.ResolveOIDCUser(ctx, "https://id.test", "employee", 0, "", model.RoleUser)
	require.NoError(t, err)
	require.False(t, created)
	require.Equal(t, target.ID, id)
}

func TestNoEmailUserSearchAndDesktopIdentity(t *testing.T) {
	_, s := testutil.NewTestDB(t)
	ctx := context.Background()
	id, _, err := s.ResolveOIDCUser(ctx, "https://id.test", "employee", 0, "员工", model.RoleUser)
	require.NoError(t, err)
	u, err := s.GetUser(ctx, id)
	require.NoError(t, err)
	// Search by username remains usable even when the IdP gave no email.
	h := handlers.NewGrants(s, nil)
	w := httptest.NewRecorder()
	h.SearchUsers(w, httptest.NewRequest("GET", "/?q="+u.Username, nil))
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), u.Username)
}

func TestDesktopExchangeReturnsStableUserIDWithoutEmail(t *testing.T) {
	_, s := testutil.NewTestDB(t)
	ctx := context.Background()
	id, _, err := s.ResolveOIDCUser(ctx, "https://id.test", "desktop", 0, "员工", model.RoleUser)
	require.NoError(t, err)
	u, err := s.GetUser(ctx, id)
	require.NoError(t, err)
	h := handlers.NewDesktopAuth(s)
	sum := sha256.Sum256([]byte("test-verifier"))
	body, _ := json.Marshal(map[string]string{"state": "test-state", "challenge": base64.RawURLEncoding.EncodeToString(sum[:])})
	req := httptest.NewRequest("POST", "/", strings.NewReader(string(body))).WithContext(auth.WithUser(ctx, u))
	w := httptest.NewRecorder()
	h.Complete(w, req)
	require.Equal(t, 200, w.Code)
	var complete struct {
		Code string `json:"code"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &complete))
	body, _ = json.Marshal(map[string]string{"state": "test-state", "code": complete.Code, "verifier": "test-verifier"})
	exchange := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.Exchange(w, httptest.NewRequest("POST", "/", strings.NewReader(string(body))))
		return w
	}
	w = exchange()
	require.Equal(t, 200, w.Code)
	var result struct {
		UserID   int64  `json:"user_id"`
		Email    string `json:"email"`
		Token    string `json:"token"`
		Username string `json:"username"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	require.Equal(t, id, result.UserID)
	require.Empty(t, result.Email)
	require.NotEmpty(t, result.Token)
	require.Equal(t, u.Username, result.Username)
	require.Equal(t, 400, exchange().Code)
}
