package oidc

import (
	"encoding/base64"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestDualClientSelection(t *testing.T) {
	browser := &oauth2.Config{ClientID: "browser", Endpoint: oauth2.Endpoint{AuthURL: "https://id.example/authorize"}}
	silent := *browser
	silent.ClientID = "silent"
	d := &Driver{oauth: browser, wecomOAuth: &silent, tenant: Tenant{Main: true}}
	for _, tc := range []struct{ mode, ua, client string }{
		{"", "Mozilla Safari", "browser"}, {"", "Mozilla wxwork/4.1", "silent"},
		{"browser", "wxwork", "browser"}, {"wecom", "Safari", "silent"},
	} {
		r := httptest.NewRequest("GET", "/start?login_mode="+tc.mode, nil)
		r.Header.Set("User-Agent", tc.ua)
		var boundState string
		r = r.WithContext(WithStart(r.Context(), Start{Silent: true, OnState: func(state string) { boundState = state }}))
		w := httptest.NewRecorder()
		require.NoError(t, d.StartFlow(w, r))
		u, err := url.Parse(w.Header().Get("Location"))
		require.NoError(t, err)
		require.Equal(t, tc.client, u.Query().Get("client_id"))
		require.Equal(t, u.Query().Get("state"), boundState, "return target uses the complete client-bound state")
		require.Equal(t, "none", u.Query().Get("prompt"))
		require.Equal(t, u.Query().Get("state"), w.Result().Cookies()[0].Value)
		bad := httptest.NewRequest("GET", "/callback?state=tampered&code=x", nil)
		bad.AddCookie(w.Result().Cookies()[0])
		_, _, err = d.HandleCallback(httptest.NewRecorder(), bad)
		require.ErrorContains(t, err, "state mismatch")
	}
	d.wecomOAuth = nil
	require.Error(t, d.StartFlow(httptest.NewRecorder(), httptest.NewRequest("GET", "/start?login_mode=wecom", nil)))
}

func TestDualClientLogoutSelectsVerifiedSessionAudience(t *testing.T) {
	d := &Driver{issuer: "https://id.example", endSession: "https://id.example/logout", oauth: &oauth2.Config{ClientID: "browser"}, wecomOAuth: &oauth2.Config{ClientID: "silent"}}
	for _, client := range []string{"browser", "silent"} {
		token := "e30." + base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"https://id.example","aud":"`+client+`"}`)) + ".sig"
		u, err := url.Parse(d.EndSessionURL(httptest.NewRequest("POST", "/logout", nil), token, "https://files.example/"))
		require.NoError(t, err)
		require.Equal(t, client, u.Query().Get("client_id"))
	}
}
