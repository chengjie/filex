package handlers_test

import (
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/brf-tech/filex/backend/internal/model"
	"github.com/stretchr/testify/require"
)

func TestPDFPreview_RouterKeepsAuthenticationAndTenantBoundary(t *testing.T) {
	pf := newPermFix(t)
	fxUpload(t, pf.URL, pf.adminTok, "alpha://", "sample.pdf", "%PDF-1.7\nhello")
	pf.override(t, map[string]string{"files.download": model.PermDeny})
	address := pf.URL + "/api/files/pdf/sample.pdf?path=" + url.QueryEscape("alpha://sample.pdf")
	status, body := fxReq(t, "GET", address, pf.memberTok, nil, "")
	require.Equal(t, http.StatusOK, status, body)
	require.Equal(t, "%PDF-1.7\nhello", body)
	resp, err := http.Get(address)
	require.NoError(t, err)
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	status, body = fxReq(t, "GET", pf.URL+"/api/files/pdf/sample.pdf?path="+url.QueryEscape("beta://sample.pdf"), pf.memberTok, nil, "")
	require.Equal(t, http.StatusNotFound, status, body)
	status, body = fxReq(t, "POST", address, pf.memberTok, nil, "")
	require.Equal(t, http.StatusMethodNotAllowed, status, body)
}

func TestPDFPreview_KeepsTokenRoot(t *testing.T) {
	f, tok := confinedFix(t)
	for _, rel := range []string{"kutu/inside.pdf", "disari/outside.pdf"} {
		require.NoError(t, os.WriteFile(filepath.Join(f.RootMain, rel), []byte("%PDF-1.7\nroot"), 0600))
	}
	for _, tc := range []struct {
		path string
		code int
	}{{"main://kutu/inside.pdf", 200}, {"main://disari/outside.pdf", 403}} {
		status, body := fxReq(t, "GET", f.URL+"/api/files/pdf/sample.pdf?path="+url.QueryEscape(tc.path), tok, nil, "")
		require.Equal(t, tc.code, status, body)
	}
}
