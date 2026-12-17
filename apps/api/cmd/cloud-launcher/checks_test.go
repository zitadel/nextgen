package main

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "rewrite apps/cloud/checks/.zitadel/policies/client_admission.json from clientDocumentHosts")

// The cloud's checks (apps/cloud/checks) read the platform project's client
// admission policy from a file, and the launcher names the hosts it admits
// (NEXTGEN_OAUTH_CLIENT_DOCUMENT_HOSTS): the two must be one list. The rest
// of the folder is internal/bootstrap/platform's test's to keep.
func TestTheCloudsChecksAdmitTheClientDocumentHostsTheLauncherNames(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "cloud", "checks", ".zitadel", "policies", "client_admission.json")

	if *update {
		body, err := json.MarshalIndent(map[string]any{
			"policy": "client_admission",
			"config": map[string]any{"document_hosts": clientDocumentHosts},
		}, "", "  ")
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, append(body, '\n'), 0o644))
	}

	body, err := os.ReadFile(path)
	require.NoError(t, err)
	var policy struct {
		Config struct {
			DocumentHosts []string `json:"document_hosts"`
		} `json:"config"`
	}
	require.NoError(t, json.Unmarshal(body, &policy))
	require.Equal(t, clientDocumentHosts, policy.Config.DocumentHosts,
		"%s does not admit the hosts the launcher names: run go test ./cmd/cloud-launcher -run TestTheCloudsChecksAdmitTheClientDocumentHostsTheLauncherNames -update, then go test ./internal/bootstrap/platform -run TestCloudChecksReadWhatThePlatformProjectDeploys -update", path)
}
