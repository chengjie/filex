package handlers_test

import (
	"encoding/json"
	"fmt"
	"github.com/brf-tech/filex/backend/internal/srvtext"
	"github.com/stretchr/testify/require"
	"net/http"
	"os"
	"testing"
)

func chineseManifest(t *testing.T) []byte {
	t.Helper()
	packPath := os.Getenv("FILEXNAS_TEST_LANGUAGE_PACK")
	if packPath == "" {
		t.Skip("workspace language-pack fixture is not configured")
	}
	raw, err := os.ReadFile(packPath)
	require.NoError(t, err)
	return raw
}

func useChinesePack(t *testing.T) {
	t.Helper()
	var manifest struct {
		Locales map[string]map[string]string `json:"ui_locales"`
	}
	require.NoError(t, json.Unmarshal(chineseManifest(t), &manifest))
	srvtext.SetPacks(srvtext.StaticPacks(manifest.Locales))
	t.Cleanup(func() { srvtext.SetPacks(nil) })
}

func TestChineseLanguagePackInstallAndRemove(t *testing.T) {
	f := newAppFixture(t, nil)
	manifest := chineseManifest(t)
	status, raw := postLanguagePack(t, f, manifest, true)
	require.Equal(t, http.StatusOK, status, string(raw))
	require.Contains(t, string(raw), `"kind":"language_pack"`)
	status, raw = postLanguagePack(t, f, manifest, false)
	require.Equal(t, http.StatusCreated, status, string(raw))
	var row struct {
		ID    int64  `json:"id"`
		State string `json:"state"`
	}
	require.NoError(t, json.Unmarshal(raw, &row))
	require.Equal(t, "running", row.State)
	anon := freshClient(t)
	status, raw = doReq(t, anon, http.MethodGet, f.srv.URL+"/api/public/ui-locales/zh", nil)
	require.Equal(t, http.StatusOK, status, string(raw))
	var served struct {
		Strings map[string]string `json:"strings"`
	}
	require.NoError(t, json.Unmarshal(raw, &served))
	require.Equal(t, "保存", served.Strings["common.save"])
	require.Equal(t, "下载", served.Strings["ctx.download"])
	require.NotEmpty(t, served.Strings["server.mail.greeting"])
	status, raw = doReq(t, f.admin, http.MethodDelete, fmt.Sprintf("%s/api/admin/app-plugins/%d", f.srv.URL, row.ID), nil)
	require.True(t, status == http.StatusOK || status == http.StatusNoContent, string(raw))
	status, raw = doReq(t, anon, http.MethodGet, f.srv.URL+"/api/public/ui-locales/zh", nil)
	require.Equal(t, http.StatusNotFound, status, string(raw))
}
