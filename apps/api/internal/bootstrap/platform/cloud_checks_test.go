package platform

import (
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	configdefaults "github.com/zitadel/nextgen/packages/config/defaults"
)

var update = flag.Bool("update", false, "rewrite apps/cloud/checks/.zitadel from what the platform project deploys")

// checkedFiles are the files of the cloud's .zitadel/ folder that people
// write and this test leaves alone: the promises the checks hold the cloud's
// sign-in to.
var checkedFiles = []string{"checks.json"}

// cloudConfigDir is apps/cloud/checks/.zitadel: the platform project's
// configuration as the hosted cloud deploys it, written as a project's
// .zitadel/ folder so `zitadel check` can check a change to it by its
// outcomes (apps/cloud/checks/README.md).
func cloudConfigDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	require.True(t, ok)
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "..", "cloud", "checks", ".zitadel")
}

// The cloud's checks read the platform project's sign-in from a folder, so
// the folder must be what EnsureDeployed deploys when the cloud launcher
// starts the server: its built-in schema base, the platform issuer on, and
// the client document hosts the launcher names (which
// cmd/cloud-launcher's test keeps in policies/client_admission.json). A
// change to what the platform project ships fails here until the folder is
// rewritten, and the folder's diff is the change the checks compare with
// the pull request's base.
func TestCloudChecksReadWhatThePlatformProjectDeploys(t *testing.T) {
	dir := cloudConfigDir(t)
	hosts := clientDocumentHosts(t, dir)

	bundle, err := platformBundle(configdefaults.DefaultBuiltinSchemaBase, OAuth{Enabled: true, ClientDocumentHosts: hosts})
	require.NoError(t, err)
	want := cloudConfigFiles(t, bundle)

	if *update {
		writeCloudConfig(t, dir, want)
	}

	got := map[string][]byte{}
	require.NoError(t, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if slices.Contains(checkedFiles, filepath.ToSlash(rel)) {
			return nil
		}
		got[filepath.ToSlash(rel)], err = os.ReadFile(path)
		return err
	}))

	const rewrite = "run go test ./internal/bootstrap/platform -run TestCloudChecksReadWhatThePlatformProjectDeploys -update"
	for path, body := range want {
		actual, ok := got[path]
		if !assert.True(t, ok, "%s is missing from %s: %s", path, dir, rewrite) {
			continue
		}
		assert.JSONEq(t, string(body), string(actual), "%s is not what the platform project deploys: %s", path, rewrite)
	}
	for path := range got {
		_, ok := want[path]
		assert.True(t, ok, "%s holds %s, which the platform project does not deploy: %s", dir, path, rewrite)
	}
}

// clientDocumentHosts reads the hosts the cloud's client admission policy
// names, as cmd/cloud-launcher's test writes them; none when the folder has
// no such policy yet.
func clientDocumentHosts(t *testing.T, dir string) []string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(dir, "policies", domain.PolicyClientAdmission+".json"))
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	var policy struct {
		Config struct {
			DocumentHosts []string `json:"document_hosts"`
		} `json:"config"`
	}
	require.NoError(t, json.Unmarshal(body, &policy))
	return policy.Config.DocumentHosts
}

// cloudConfigFiles writes bundle as the files of a .zitadel/ folder, by the
// path each goes in. The login flow is the server's default document as
// shipped: the bundle decodes it, so the folder holds what decodes to it.
func cloudConfigFiles(t *testing.T, bundle service.BuildReleaseInput) map[string][]byte {
	t.Helper()
	files := map[string][]byte{}
	add := func(path string, value any) {
		body, err := json.MarshalIndent(value, "", "  ")
		require.NoError(t, err)
		files[path] = append(body, '\n')
	}

	require.Len(t, bundle.Schemas, 1, "the platform user schema; a schema the platform project adds needs its file here")
	var schema any
	require.NoError(t, json.Unmarshal(bundle.Schemas[0].Document, &schema))
	add("schemas/platform-human-user.json", schema)

	require.Len(t, bundle.FlowDefinitions, 1, "the default login flow; a flow the platform project adds needs its file here")
	flow := configdefaults.DefaultLoginFlowDefinition()
	var shipped struct {
		Name       string            `json:"name"`
		UserSchema string            `json:"user_schema"`
		Purposes   map[string]string `json:"purposes"`
	}
	require.NoError(t, json.Unmarshal(flow, &shipped))
	request := bundle.FlowDefinitions[0].Request
	require.Equal(t, request.Name, shipped.Name, "the platform project's login flow is no longer the shipped default")
	require.Equal(t, request.UserSchema, shipped.UserSchema)
	require.Equal(t, request.Purposes, shipped.Purposes)
	files["flows/"+shipped.Name+".json"] = flow

	for _, policy := range bundle.Policies {
		add("policies/"+policy.Name+".json", struct {
			Policy string         `json:"policy"`
			Config map[string]any `json:"config"`
		}{policy.Name, policy.Config})
	}

	require.NotNil(t, bundle.OAuth, "the cloud turns the platform issuer on")
	add("oauth/oauth.json", map[string]bool{"enabled": bundle.OAuth.Enabled})

	require.Nil(t, bundle.Branding, "branding the platform project deploys needs its file here")
	require.Empty(t, bundle.IDPs, "a connection the platform project deploys needs its file here")
	require.Empty(t, bundle.Applications, "an application the platform project deploys needs its file here")
	return files
}

// writeCloudConfig replaces the folder's generated files with want, keeping
// the files people write.
func writeCloudConfig(t *testing.T, dir string, want map[string][]byte) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		require.NoError(t, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			require.NoError(t, os.RemoveAll(filepath.Join(dir, entry.Name())))
		}
	}
	for path, body := range want {
		target := filepath.Join(dir, filepath.FromSlash(path))
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(t, os.WriteFile(target, body, 0o644))
	}
}
