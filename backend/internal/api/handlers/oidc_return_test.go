package handlers_test

import (
	"github.com/stretchr/testify/require"
	"net/http"
	"net/url"
	"testing"
)

func TestOIDCReturnEntry(t *testing.T) {
	for _, tc := range []struct{ input, want string }{{"/wecom/", "/wecom/"}, {"/drive/", "/drive/"}, {"//evil.test", "/admin/"}, {"https://evil.test", "/admin/"}, {"/wecom/../evil", "/admin/"}} {
		t.Run(tc.input, func(t *testing.T) {
			srv, _, _ := ssoServer(t)
			c := ssoBrowser(t, srv.URL)
			// An old return cookie cannot override the server's state-bound target.
			u, _ := url.Parse(srv.URL)
			c.Jar.SetCookies(u, []*http.Cookie{{Name: "filex_oidc_return", Value: "/drive/", Path: "/"}})
			status, _, body := ssoStart(t, c, srv.URL, url.Values{"return_to": {tc.input}})
			require.Equal(t, http.StatusOK, status)
			require.True(t, ssoBouncesTo(body, tc.want), "unexpected return page")
			require.True(t, ssoSignedIn(t, c, srv.URL))
		})
	}
}
