//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
)

// A project adds a hostname, proves it with a TXT record and has it alone,
// until it removes it.
func TestProjectDomainsAPI(t *testing.T) {
	t.Parallel()
	h := harness.EnsureTestServer(t)
	projectClient := func(t *testing.T) (*helpers.ApiClient, api.ProjectID) {
		t.Helper()
		project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false, nil)
		require.NoError(t, err)
		client, err := helpers.NewApiClient(h.URL)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, client, project)
		return client, api.ProjectID(project.ID)
	}
	client, projectID := projectClient(t)
	otherClient, otherProjectID := projectClient(t)
	hostname := "auth-" + strings.ToLower(helpers.RandString(12)) + ".example.com"

	add := func(t *testing.T, client *helpers.ApiClient, projectID api.ProjectID, hostname string) *api.ProjectDomain {
		t.Helper()
		res, err := client.AddProjectDomain(t.Context(), &api.AddProjectDomainRequest{Hostname: hostname}, api.AddProjectDomainParams{ProjectID: projectID})
		require.NoError(t, err)
		added, ok := res.(*api.ProjectDomain)
		require.True(t, ok, helpers.MustMarshal(t, res))
		return added
	}
	verify := func(t *testing.T, client *helpers.ApiClient, projectID api.ProjectID, id api.DomainID) api.VerifyProjectDomainRes {
		t.Helper()
		res, err := client.VerifyProjectDomain(t.Context(), api.VerifyProjectDomainParams{ProjectID: projectID, DomainID: id})
		require.NoError(t, err)
		return res
	}
	refused := func(t *testing.T, res any, status int, code string) {
		t.Helper()
		gotStatus, gotCode, _, ok := errorResponseParts(t, res)
		require.True(t, ok, helpers.MustMarshal(t, res))
		assert.Equal(t, status, gotStatus)
		assert.Equal(t, code, gotCode)
	}

	added := add(t, client, projectID, strings.ToUpper(hostname))
	assert.Equal(t, hostname, added.Hostname)
	assert.Equal(t, api.ProjectDomainStatusPending, added.Status)
	require.Len(t, added.DNSRecords, 1)
	record := added.DNSRecords[0]
	assert.Equal(t, api.DomainDNSRecordTypeTXT, record.Type)
	assert.Equal(t, "_zitadel-challenge."+hostname, record.Name)
	assert.Equal(t, added, add(t, client, projectID, hostname), "adding it again answers what is stored")

	refused(t, verify(t, client, projectID, added.ID), http.StatusConflict, domain.ErrProjectDomainNotProven(nil).Code)

	// The other project's record is another one, so the first project's does
	// not prove the hostname for it.
	others := add(t, otherClient, otherProjectID, hostname)
	assert.NotEqual(t, record.Value, others.DNSRecords[0].Value)
	harness.DNS.SetTXT(record.Name, record.Value)
	refused(t, verify(t, otherClient, otherProjectID, others.ID), http.StatusConflict, domain.ErrProjectDomainNotProven(nil).Code)

	verified, ok := verify(t, client, projectID, added.ID).(*api.ProjectDomain)
	require.True(t, ok)
	assert.Equal(t, api.ProjectDomainStatusVerified, verified.Status)
	assert.True(t, verified.VerifiedAt.IsSet())

	harness.DNS.SetTXT(record.Name, record.Value, others.DNSRecords[0].Value)
	refused(t, verify(t, otherClient, otherProjectID, others.ID), http.StatusConflict, domain.ErrProjectDomainTaken().Code)

	// A domain is read and removed under its own project only.
	foreign, err := otherClient.GetProjectDomain(t.Context(), api.GetProjectDomainParams{ProjectID: otherProjectID, DomainID: added.ID})
	require.NoError(t, err)
	refused(t, foreign, http.StatusNotFound, domain.ErrProjectDomainNotFound().Code)
	remove := func(t *testing.T, client *helpers.ApiClient, projectID api.ProjectID, id api.DomainID) {
		t.Helper()
		res, err := client.RemoveProjectDomain(t.Context(), api.RemoveProjectDomainParams{ProjectID: projectID, DomainID: id})
		require.NoError(t, err)
		require.IsType(t, &api.RemoveProjectDomainNoContent{}, res, helpers.MustMarshal(t, res))
	}
	remove(t, otherClient, otherProjectID, added.ID)
	read, err := client.GetProjectDomain(t.Context(), api.GetProjectDomainParams{ProjectID: projectID, DomainID: added.ID})
	require.NoError(t, err)
	assert.Equal(t, verified, read, "the other project's removal changed nothing")

	remove(t, client, projectID, added.ID)
	remove(t, client, projectID, added.ID)
	_, ok = verify(t, otherClient, otherProjectID, others.ID).(*api.ProjectDomain)
	assert.True(t, ok, "a removed domain is free for the next project")

	list, err := client.ListProjectDomains(t.Context(), api.ListProjectDomainsParams{ProjectID: projectID})
	require.NoError(t, err)
	page, ok := list.(*api.ListProjectDomainsResponse)
	require.True(t, ok, helpers.MustMarshal(t, list))
	assert.Empty(t, page.Domains)
	assert.NotNil(t, page.Domains)
}

func TestProjectDomainsAPI_RefusedHostnames(t *testing.T) {
	t.Parallel()
	h := harness.EnsureTestServer(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false, nil)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(h.URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	for hostname, code := range map[string]string{
		"*.example.com":            domain.ErrProjectDomainInvalid().Code,
		"https://auth.example.com": domain.ErrProjectDomainInvalid().Code,
		"127.0.0.1":                domain.ErrProjectDomainInvalid().Code,
		strings.TrimPrefix(helpers.ReservedDomainOrigin, "https://"): domain.ErrProjectDomainReserved().Code,
	} {
		res, err := client.AddProjectDomain(t.Context(), &api.AddProjectDomainRequest{Hostname: hostname}, api.AddProjectDomainParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		status, got, _, ok := errorResponseParts(t, res)
		require.True(t, ok, helpers.MustMarshal(t, res))
		assert.Equal(t, http.StatusBadRequest, status, hostname)
		assert.Equal(t, code, got, hostname)
	}
}
