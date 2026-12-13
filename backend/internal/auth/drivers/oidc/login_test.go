package oidc_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/brf-tech/filex/backend/internal/auth/drivers/oidc"
	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/brf-tech/filex/backend/internal/testutil"
	jose "github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/require"
)

func TestOIDCVerifiedSubjectLoginWithoutEmail(t *testing.T) {
	_, store := testutil.NewTestDB(t)
	ctx := context.Background()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	require.NoError(t, err)
	claims := map[string]any{}
	var issuer string
	var raw string
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"issuer": issuer, "authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey, Algorithm: "RS256", Use: "sig"}}})
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"access_token": "test-only", "token_type": "Bearer", "id_token": raw})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	issuer = srv.URL
	d := oidc.New(store)
	require.NoError(t, d.Init(ctx, map[string]any{"allow_no_email": true, "issuer": issuer, "client_id": "filex-test", "client_secret": "test-only", "redirect_url": "http://filex.test/callback", "wecom_client_id": "filex-wecom", "wecom_client_secret": "silent-test"}))
	audience := "filex-test"
	mode := "browser"
	sign := func(sub string) {
		claims["iss"] = issuer
		claims["sub"] = sub
		claims["aud"] = audience
		claims["exp"] = time.Now().Add(time.Hour).Unix()
		b, _ := json.Marshal(claims)
		signed, e := signer.Sign(b)
		require.NoError(t, e)
		raw, e = signed.CompactSerialize()
		require.NoError(t, e)
	}
	login := func() (*model.User, string, error) {
		start := httptest.NewRecorder()
		require.NoError(t, d.StartFlow(start, httptest.NewRequest("GET", "http://filex.test/start?login_mode="+mode, nil)))
		loc, e := url.Parse(start.Header().Get("Location"))
		require.NoError(t, e)
		require.NotContains(t, loc.Query().Get("scope"), "email")
		expected := "filex-test"
		if mode == "wecom" {
			expected = "filex-wecom"
		}
		require.Equal(t, expected, loc.Query().Get("client_id"))
		req := httptest.NewRequest("GET", "http://filex.test/callback?code=code&state="+url.QueryEscape(loc.Query().Get("state")), nil)
		req.AddCookie(start.Result().Cookies()[0])
		return d.HandleCallback(httptest.NewRecorder(), req)
	}
	claims["name"] = "测试员工"
	sign("stable")
	u, token, err := login()
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.Empty(t, u.Email)
	require.Equal(t, "测试员工", u.DisplayName)
	claims["email"] = "changed@test.invalid"
	claims["name"] = "改名"
	sign("stable")
	again, _, err := login()
	require.NoError(t, err)
	require.Equal(t, u.ID, again.ID)
	require.Equal(t, "改名", again.DisplayName)
	require.Empty(t, again.Email, "unverified email is not adopted")
	claims["email_verified"] = true
	sign("stable")
	verified, _, err := login()
	require.NoError(t, err)
	require.Equal(t, u.ID, verified.ID)
	require.Equal(t, "changed@test.invalid", verified.Email)
	sign("other")
	collision, _, err := login()
	require.Error(t, err, "upstream refuses an address bound to another identity")
	require.Nil(t, collision, "the collision cannot open the existing account")
	sign("stable")
	username := again.Username
	for _, tc := range []struct {
		label         string
		name, display any
		want          string
	}{
		{"casdoor Chinese display name", "ZhangSan", " 张三 ", "张三"},
		{"renamed in Casdoor", "ZhangSan", "新姓名", "新姓名"},
		{"missing claims preserve name", nil, nil, "新姓名"},
		{"blank claims preserve name", " ", "\t", "新姓名"},
		{"invalid types preserve name", 123, []string{"invalid"}, "新姓名"},
		{"standard OIDC fallback", "标准姓名", " ", "标准姓名"},
		{"invalid display type falls back", "标准姓名二", 123, "标准姓名二"},
		{"unicode length limit", "login", strings.Repeat("中", 101), strings.Repeat("中", 100)},
	} {
		t.Run(tc.label, func(t *testing.T) {
			claims["name"], claims["displayName"] = tc.name, tc.display
			sign("stable")
			got, _, err := login()
			require.NoError(t, err)
			require.Equal(t, u.ID, got.ID)
			require.Equal(t, username, got.Username)
			require.Equal(t, "changed@test.invalid", got.Email)
			require.Equal(t, model.RoleUser, got.Role)
			require.Equal(t, tc.want, got.DisplayName)
			saved, err := store.GetUser(ctx, u.ID)
			require.NoError(t, err)
			require.Equal(t, tc.want, saved.DisplayName)
		})
	}
	claims["name"], claims["displayName"] = "ZhangSan", "张三"
	mode, audience = "wecom", "filex-wecom"
	sign("stable")
	silent, _, err := login()
	require.NoError(t, err)
	require.Equal(t, u.ID, silent.ID, "both clients must resolve the same identity")
	// A browser token must never be accepted by the silent client's verifier.
	audience = "filex-test"
	sign("stable")
	_, _, err = login()
	require.Error(t, err)
	mode = "browser"
	// An identical email claim never links a different subject to this account.
	sign("other")
	other, _, err := login()
	require.Error(t, err)
	require.Nil(t, other)
	delete(claims, "email")
	sign("other")
	other, _, err = login()
	require.NoError(t, err)
	require.NotEqual(t, u.ID, other.ID)
	require.Equal(t, "张三", other.DisplayName)
	// The extension is opt-in for new accounts. Existing verified bindings
	// continue to sign in without an email when the option is absent.
	require.NoError(t, d.Init(ctx, map[string]any{"issuer": issuer, "client_id": "filex-test", "client_secret": "test-only", "redirect_url": "http://filex.test/callback"}))
	sign("other")
	bound, _, err := login()
	require.NoError(t, err)
	require.Equal(t, other.ID, bound.ID)
	sign("unbound-without-email")
	_, _, err = login()
	require.Error(t, err)
	noEmailCount, err := store.CountUsers(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 2, noEmailCount, "default setting cannot provision a no-email identity")
	require.NoError(t, store.SetUserEnabled(ctx, u.ID, false))
	beforeDisabled, err := store.GetUser(ctx, u.ID)
	require.NoError(t, err)
	claims["displayName"] = "不应写入"
	sign("stable")
	_, _, err = login()
	require.ErrorContains(t, err, "disabled")
	afterDisabled, err := store.GetUser(ctx, u.ID)
	require.NoError(t, err)
	require.Equal(t, beforeDisabled.DisplayName, afterDisabled.DisplayName)
	sign("")
	_, _, err = login()
	require.Error(t, err)
	// Signed by the trusted key but for a different audience is still refused.
	sign("wrong-aud")
	claims["aud"] = "other-client"
	b, _ := json.Marshal(claims)
	signed, _ := signer.Sign(b)
	raw, _ = signed.CompactSerialize()
	_, _, err = login()
	require.Error(t, err)
	count, err := store.CountUsers(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 2, count)
}
