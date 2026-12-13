package authsetup_test

import (
	"github.com/brf-tech/filex/backend/internal/authsetup"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestWecomUsesManagedSecretBoundary(t *testing.T) {
	entry := authsetup.NewEnvEntry("oidc", "test", map[string]any{
		"client_id": "browser", "client_secret": "browser-test-only",
		"wecom_client_id": "silent", "wecom_client_secret": "silent-test-only",
	}, nil, nil, false)
	require.Equal(t, "silent", entry.Display["wecom_client_id"])
	require.NotContains(t, entry.Display, "client_secret")
	require.NotContains(t, entry.Display, "wecom_client_secret")
	require.ElementsMatch(t, []string{"client_secret", "wecom_client_secret"}, entry.Secrets)
	field, ok := authsetup.FieldOf("oidc", "wecom_client_secret")
	require.True(t, ok)
	require.Equal(t, authsetup.FieldSecret, field.Kind)
}
