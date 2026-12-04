package domain_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

const retentionOrigin = "https://app.acme.com"

// deployRetaining deploys release to retentionOrigin over previous, the deployment it
// replaces there (nil for none), keeping keep, as the deployment service does.
func deployRetaining(t *testing.T, id, release string, keep int, previous *domain.Deployment) *domain.Deployment {
	t.Helper()
	entity, err := domain.NewDeployment("proj_1", release, domain.DeploymentOriginKindPrimary, []string{retentionOrigin}, domain.DeploymentMetadata{})
	require.NoError(t, err)
	entity.ID = id
	var read []domain.OriginDeployment
	if previous != nil {
		read = []domain.OriginDeployment{{
			Origin: retentionOrigin, DeploymentID: previous.ID, ReleaseID: previous.ReleaseID, RetainedDeployments: previous.Targets[0].RetainedDeployments,
		}}
	}
	entity.AssignRetainedDeployments(read, previous, keep)
	return entity
}

func retainedIDs(entity *domain.Deployment) []string {
	var ids []string
	for _, retained := range entity.Targets[0].RetainedDeployments {
		ids = append(ids, retained.DeploymentID)
	}
	return ids
}

// The four deploys of ADR 091: keep 0 cuts every earlier deployment off, and
// a later higher keep does not bring them back.
func TestAssignRetainedDeployments_ADRTable(t *testing.T) {
	t.Parallel()

	dep1 := deployRetaining(t, "dep_1", "rel_1", 0, nil)
	dep2 := deployRetaining(t, "dep_2", "rel_2", 2, dep1)
	dep3 := deployRetaining(t, "dep_3", "rel_3", 0, dep2)
	dep4 := deployRetaining(t, "dep_4", "rel_4", 2, dep3)

	assert.Empty(t, retainedIDs(dep1))
	assert.Equal(t, []string{"dep_1"}, retainedIDs(dep2))
	assert.Empty(t, retainedIDs(dep3))
	assert.Equal(t, []string{"dep_3"}, retainedIDs(dep4))

	serving, ok := dep4.ServingRequestedRelease(retentionOrigin, "rel_3")
	require.True(t, ok)
	assert.Equal(t, domain.RetainedDeployment{DeploymentID: "dep_3", ReleaseID: "rel_3"}, serving)
	_, ok = dep4.ServingRequestedRelease(retentionOrigin, "rel_1")
	assert.False(t, ok, "rel_3 cut rel_1 off")
}

func TestNextRetainedDeployments(t *testing.T) {
	t.Parallel()

	previous := &domain.OriginDeployment{DeploymentID: "dep_3", ReleaseID: "rel_3", RetainedDeployments: []domain.RetainedDeployment{
		{DeploymentID: "dep_2", ReleaseID: "rel_2"},
		{DeploymentID: "dep_1", ReleaseID: "rel_1"},
	}}
	assert.Nil(t, domain.NextRetainedDeployments(nil, 2), "nothing deployed before")
	assert.Nil(t, domain.NextRetainedDeployments(previous, 0))
	assert.Equal(t, []domain.RetainedDeployment{{DeploymentID: "dep_3", ReleaseID: "rel_3"}, {DeploymentID: "dep_2", ReleaseID: "rel_2"}},
		domain.NextRetainedDeployments(previous, 2), "newest first, cut to keep")
	assert.Len(t, domain.NextRetainedDeployments(previous, domain.MaxRetentionKeep), 3, "never further back than the previous list")
}

// A primary deployment replaces only the newest primary deployment on a
// target. An origin whose newest row belongs to an older deployment was not
// served by it, so a cut in between still holds.
func TestAssignRetainedDeployments_PrimaryReplacesOnlyTheCurrentDeployment(t *testing.T) {
	t.Parallel()

	const otherOrigin = "https://www.acme.com"
	current := &domain.Deployment{ID: "dep_2", ReleaseID: "rel_2", Targets: []domain.DeploymentTarget{{Origin: otherOrigin}}}
	entity, err := domain.NewDeployment("proj_1", "rel_3", domain.DeploymentOriginKindPrimary, []string{retentionOrigin, otherOrigin}, domain.DeploymentMetadata{})
	require.NoError(t, err)
	entity.AssignRetainedDeployments([]domain.OriginDeployment{
		{Origin: retentionOrigin, DeploymentID: "dep_1", ReleaseID: "rel_1"},
		{Origin: otherOrigin, DeploymentID: "dep_2", ReleaseID: "rel_2"},
	}, current, 2)

	assert.Equal(t, retentionOrigin, entity.Targets[0].Origin)
	assert.Empty(t, entity.Targets[0].RetainedDeployments)
	assert.Equal(t, []domain.RetainedDeployment{{DeploymentID: "dep_2", ReleaseID: "rel_2"}}, entity.Targets[1].RetainedDeployments)

}

// A rollback deploys the origins its deployment froze. An origin it leaves out
// is served by no deployment until the next deploy reaches it, so that deploy
// retains nothing there; a rollback covering every origin retains as any
// deploy does.
func TestAssignRetainedDeployments_AfterARollback(t *testing.T) {
	t.Parallel()

	const otherOrigin = "https://www.acme.com"
	deploy := func(id string, current *domain.Deployment, read ...domain.OriginDeployment) *domain.Deployment {
		entity, err := domain.NewDeployment("proj_1", "rel_"+id, domain.DeploymentOriginKindPrimary, []string{retentionOrigin, otherOrigin}, domain.DeploymentMetadata{})
		require.NoError(t, err)
		entity.ID = id
		entity.AssignRetainedDeployments(read, current, 2)
		return entity
	}

	t.Run("an origin the rollback left out starts empty", func(t *testing.T) {
		rollback := &domain.Deployment{ID: "dep_r", ReleaseID: "rel_a", Targets: []domain.DeploymentTarget{
			{Origin: otherOrigin, RetainedDeployments: []domain.RetainedDeployment{{DeploymentID: "dep_b", ReleaseID: "rel_b"}}},
		}}
		next := deploy("dep_e", rollback,
			domain.OriginDeployment{Origin: retentionOrigin, DeploymentID: "dep_b", ReleaseID: "rel_b"},
			domain.OriginDeployment{Origin: otherOrigin, DeploymentID: "dep_r", ReleaseID: "rel_a", RetainedDeployments: rollback.Targets[0].RetainedDeployments},
		)
		assert.Empty(t, next.Targets[0].RetainedDeployments, "no deployment served it")
		assert.Equal(t, []domain.RetainedDeployment{{DeploymentID: "dep_r", ReleaseID: "rel_a"}, {DeploymentID: "dep_b", ReleaseID: "rel_b"}},
			next.Targets[1].RetainedDeployments)
	})

	t.Run("a rollback covering every origin retains as any deploy", func(t *testing.T) {
		rollback := &domain.Deployment{ID: "dep_r", ReleaseID: "rel_a"}
		next := deploy("dep_e", rollback,
			domain.OriginDeployment{Origin: retentionOrigin, DeploymentID: "dep_r", ReleaseID: "rel_a"},
			domain.OriginDeployment{Origin: otherOrigin, DeploymentID: "dep_r", ReleaseID: "rel_a"},
		)
		for _, target := range next.Targets {
			assert.Equal(t, []domain.RetainedDeployment{{DeploymentID: "dep_r", ReleaseID: "rel_a"}}, target.RetainedDeployments, target.Origin)
		}
	})
}

// A preview URL always serves its newest deployment, so a preview deploy
// retains nothing on any target, whatever keep says.
func TestAssignRetainedDeployments_PreviewRetainsNone(t *testing.T) {
	t.Parallel()

	const otherPreview = "https://pr-2.acme.com"
	preview, err := domain.NewDeployment("proj_1", "rel_3", domain.DeploymentOriginKindPreview, []string{retentionOrigin, otherPreview}, domain.DeploymentMetadata{})
	require.NoError(t, err)
	previous := &domain.Deployment{ID: "dep_2", ReleaseID: "rel_2", OriginKind: domain.DeploymentOriginKindPreview}
	preview.AssignRetainedDeployments([]domain.OriginDeployment{
		{Origin: retentionOrigin, DeploymentID: "dep_2", ReleaseID: "rel_2", Kind: domain.DeploymentOriginKindPreview,
			RetainedDeployments: []domain.RetainedDeployment{{DeploymentID: "dep_1", ReleaseID: "rel_1"}}},
		{Origin: otherPreview, DeploymentID: "dep_2", ReleaseID: "rel_2", Kind: domain.DeploymentOriginKindPreview},
	}, previous, domain.MaxRetentionKeep)

	for _, target := range preview.Targets {
		assert.Empty(t, target.RetainedDeployments, target.Origin)
	}
}

func TestServingRequestedRelease(t *testing.T) {
	t.Parallel()

	newest := &domain.Deployment{ID: "dep_4", ReleaseID: "rel_4", Targets: []domain.DeploymentTarget{
		{Origin: retentionOrigin, RetainedDeployments: []domain.RetainedDeployment{
			{DeploymentID: "dep_3", ReleaseID: "rel_2"},
			{DeploymentID: "dep_2", ReleaseID: "rel_3"},
			{DeploymentID: "dep_1", ReleaseID: "rel_2"},
		}},
		{Origin: "https://www.acme.com", RetainedDeployments: []domain.RetainedDeployment{{DeploymentID: "dep_0", ReleaseID: "rel_0"}}},
	}}
	// Stored retained deployments on a preview are never served.
	preview := *newest
	preview.OriginKind = domain.DeploymentOriginKindPreview

	for name, tc := range map[string]struct {
		origin, release string
		want            string
	}{
		"the newest deployment's own release":     {retentionOrigin, "rel_4", "dep_4"},
		"the newest listed deployment of release": {retentionOrigin, "rel_2", "dep_3"},
		"a listed deployment":                     {retentionOrigin, "rel_3", "dep_2"},
		"another target's list is out of reach":   {retentionOrigin, "rel_0", ""},
		"a release nothing lists":                 {retentionOrigin, "rel_9", ""},
		"nothing requested":                       {retentionOrigin, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			serving, ok := newest.ServingRequestedRelease(tc.origin, tc.release)
			assert.Equal(t, tc.want != "", ok)
			assert.Equal(t, tc.want, serving.DeploymentID)

			serving, ok = preview.ServingRequestedRelease(tc.origin, tc.release)
			want := ""
			if tc.release == "rel_4" {
				want = "dep_4"
			}
			assert.Equal(t, want != "", ok, "preview")
			assert.Equal(t, want, serving.DeploymentID, "preview")
		})
	}
}

func TestNewReleaseRetention(t *testing.T) {
	t.Parallel()

	for _, keep := range []int{0, domain.MaxRetentionKeep} {
		got, err := domain.NewReleaseRetention(keep)
		require.NoError(t, err)
		assert.Equal(t, keep, got.Keep)
	}
	for _, keep := range []int{-1, domain.MaxRetentionKeep + 1} {
		_, err := domain.NewReleaseRetention(keep)
		assert.ErrorIs(t, err, domain.ErrReleaseInvalid(nil, nil))
	}
	assert.Equal(t, 0, (*domain.Release)(nil).RetentionKeep())
	assert.Equal(t, 0, (&domain.Release{}).RetentionKeep())
	assert.Equal(t, 2, (&domain.Release{Retention: &domain.ReleaseRetention{Keep: 2}}).RetentionKeep())
}

// Release retention settings are content: they change the hash, by their keep.
func TestReleaseContentHashCoversRetention(t *testing.T) {
	t.Parallel()

	none := domain.ReleaseContentHash(pointers(), nil)
	keep0 := domain.ReleaseContentHash(pointers(), &domain.ReleaseRetention{Keep: 0})
	keep2 := domain.ReleaseContentHash(pointers(), &domain.ReleaseRetention{Keep: 2})
	assert.NotEqual(t, none, keep0)
	assert.NotEqual(t, keep0, keep2)

	withRetention := content()
	withRetention.Retention = &domain.ReleaseRetention{Keep: 2}
	release, err := domain.NewRelease("proj_1", withRetention, domain.ReleaseMetadata{})
	require.NoError(t, err)
	assert.Equal(t, keep2, release.ContentHash)
	assert.Equal(t, 2, release.RetentionKeep())
}

func TestBoundRequestedRelease(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "rel_01KB3F7Y4Q2M8XVN", domain.BoundRequestedRelease("rel_01KB3F7Y4Q2M8XVN"))
	long := domain.BoundRequestedRelease(strings.Repeat("é", domain.MaxRequestedReleaseLength))
	assert.LessOrEqual(t, len(long), domain.MaxRequestedReleaseLength)
	assert.True(t, utf8.ValidString(long), "cut on a rune boundary")
	assert.True(t, utf8.ValidString(domain.BoundRequestedRelease("rel_\xff")))
}
