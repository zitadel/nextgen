package domain_test

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

const pinOrigin = "https://app.acme.com"

// deployPinned deploys release to pinOrigin over previous, the deployment it
// replaces there (nil for none), keeping keep, as the deployment service does.
func deployPinned(t *testing.T, id, release string, keep int, previous *domain.Deployment) *domain.Deployment {
	t.Helper()
	entity, err := domain.NewDeployment("proj_1", release, domain.DeploymentOriginKindPrimary, []string{pinOrigin}, domain.DeploymentMetadata{})
	require.NoError(t, err)
	entity.ID = id
	var read []domain.OriginDeployment
	if previous != nil {
		read = []domain.OriginDeployment{{
			Origin: pinOrigin, DeploymentID: previous.ID, ReleaseID: previous.ReleaseID, PinList: previous.Targets[0].PinList,
		}}
	}
	entity.AssignPinLists(read, previous, keep)
	return entity
}

func pinIDs(entity *domain.Deployment) []string {
	var ids []string
	for _, pin := range entity.Targets[0].PinList {
		ids = append(ids, pin.DeploymentID)
	}
	return ids
}

// The four deploys of ADR 091: keep 0 cuts every earlier deployment off, and
// a later higher keep does not bring them back.
func TestAssignPinLists_ADRTable(t *testing.T) {
	t.Parallel()

	dep1 := deployPinned(t, "dep_1", "rel_1", 0, nil)
	dep2 := deployPinned(t, "dep_2", "rel_2", 2, dep1)
	dep3 := deployPinned(t, "dep_3", "rel_3", 0, dep2)
	dep4 := deployPinned(t, "dep_4", "rel_4", 2, dep3)

	assert.Empty(t, pinIDs(dep1))
	assert.Equal(t, []string{"dep_1"}, pinIDs(dep2))
	assert.Empty(t, pinIDs(dep3))
	assert.Equal(t, []string{"dep_3"}, pinIDs(dep4))

	pin, ok := dep4.ServingPin(pinOrigin, "rel_3")
	require.True(t, ok)
	assert.Equal(t, domain.DeploymentPin{DeploymentID: "dep_3", ReleaseID: "rel_3"}, pin)
	_, ok = dep4.ServingPin(pinOrigin, "rel_1")
	assert.False(t, ok, "rel_3 cut rel_1 off")
}

func TestNextPinList(t *testing.T) {
	t.Parallel()

	previous := &domain.OriginDeployment{DeploymentID: "dep_3", ReleaseID: "rel_3", PinList: []domain.DeploymentPin{
		{DeploymentID: "dep_2", ReleaseID: "rel_2"},
		{DeploymentID: "dep_1", ReleaseID: "rel_1"},
	}}
	assert.Nil(t, domain.NextPinList(nil, 2), "nothing deployed before")
	assert.Nil(t, domain.NextPinList(previous, 0))
	assert.Equal(t, []domain.DeploymentPin{{DeploymentID: "dep_3", ReleaseID: "rel_3"}, {DeploymentID: "dep_2", ReleaseID: "rel_2"}},
		domain.NextPinList(previous, 2), "newest first, cut to keep")
	assert.Len(t, domain.NextPinList(previous, domain.MaxPinningKeep), 3, "never further back than the previous list")
}

// A primary deployment replaces only the newest primary deployment on a
// target. An origin whose newest row belongs to an older deployment was not
// served by it, so a cut in between still holds.
func TestAssignPinLists_PrimaryReplacesOnlyTheCurrentDeployment(t *testing.T) {
	t.Parallel()

	const otherOrigin = "https://www.acme.com"
	current := &domain.Deployment{ID: "dep_2", ReleaseID: "rel_2", Targets: []domain.DeploymentTarget{{Origin: otherOrigin}}}
	entity, err := domain.NewDeployment("proj_1", "rel_3", domain.DeploymentOriginKindPrimary, []string{pinOrigin, otherOrigin}, domain.DeploymentMetadata{})
	require.NoError(t, err)
	entity.AssignPinLists([]domain.OriginDeployment{
		{Origin: pinOrigin, DeploymentID: "dep_1", ReleaseID: "rel_1"},
		{Origin: otherOrigin, DeploymentID: "dep_2", ReleaseID: "rel_2"},
	}, current, 2)

	assert.Equal(t, pinOrigin, entity.Targets[0].Origin)
	assert.Empty(t, entity.Targets[0].PinList)
	assert.Equal(t, []domain.DeploymentPin{{DeploymentID: "dep_2", ReleaseID: "rel_2"}}, entity.Targets[1].PinList)

	preview, err := domain.NewDeployment("proj_1", "rel_3", domain.DeploymentOriginKindPreview, []string{pinOrigin}, domain.DeploymentMetadata{})
	require.NoError(t, err)
	preview.AssignPinLists([]domain.OriginDeployment{{Origin: pinOrigin, DeploymentID: "dep_1", ReleaseID: "rel_1"}}, nil, 1)
	assert.Equal(t, []domain.DeploymentPin{{DeploymentID: "dep_1", ReleaseID: "rel_1"}}, preview.Targets[0].PinList,
		"a preview URL is replaced by its own newest deployment")
}

func TestServingPin(t *testing.T) {
	t.Parallel()

	newest := &domain.Deployment{ID: "dep_4", ReleaseID: "rel_4", Targets: []domain.DeploymentTarget{
		{Origin: pinOrigin, PinList: []domain.DeploymentPin{
			{DeploymentID: "dep_3", ReleaseID: "rel_2"},
			{DeploymentID: "dep_2", ReleaseID: "rel_3"},
			{DeploymentID: "dep_1", ReleaseID: "rel_2"},
		}},
		{Origin: "https://www.acme.com", PinList: []domain.DeploymentPin{{DeploymentID: "dep_0", ReleaseID: "rel_0"}}},
	}}

	for name, tc := range map[string]struct {
		origin, release string
		want            string
	}{
		"the newest deployment's own release":     {pinOrigin, "rel_4", "dep_4"},
		"the newest listed deployment of release": {pinOrigin, "rel_2", "dep_3"},
		"a listed deployment":                     {pinOrigin, "rel_3", "dep_2"},
		"another target's list is out of reach":   {pinOrigin, "rel_0", ""},
		"a release nothing lists":                 {pinOrigin, "rel_9", ""},
		"not a release id":                        {pinOrigin, "main", ""},
		"no pin":                                  {pinOrigin, "", ""},
	} {
		t.Run(name, func(t *testing.T) {
			pin, ok := newest.ServingPin(tc.origin, tc.release)
			assert.Equal(t, tc.want != "", ok)
			assert.Equal(t, tc.want, pin.DeploymentID)
		})
	}
}

func TestNewReleasePinning(t *testing.T) {
	t.Parallel()

	absent, err := domain.NewReleasePinning(nil)
	require.NoError(t, err)
	assert.Equal(t, 0, absent.Keep)
	for _, keep := range []int{0, domain.MaxPinningKeep} {
		got, err := domain.NewReleasePinning(&keep)
		require.NoError(t, err)
		assert.Equal(t, keep, got.Keep)
	}
	for _, keep := range []int{-1, domain.MaxPinningKeep + 1} {
		_, err := domain.NewReleasePinning(&keep)
		assert.ErrorIs(t, err, domain.ErrReleaseInvalid(nil, nil))
	}
	assert.Equal(t, 0, (*domain.Release)(nil).PinningKeep())
	assert.Equal(t, 0, (&domain.Release{}).PinningKeep())
	assert.Equal(t, 2, (&domain.Release{Pinning: &domain.ReleasePinning{Keep: 2}}).PinningKeep())
}

// Pinning settings are content: they change the hash, by their keep.
func TestReleaseContentHashCoversPinning(t *testing.T) {
	t.Parallel()

	none := domain.ReleaseContentHash(pointers(), nil)
	keep0 := domain.ReleaseContentHash(pointers(), &domain.ReleasePinning{Keep: 0})
	keep2 := domain.ReleaseContentHash(pointers(), &domain.ReleasePinning{Keep: 2})
	assert.NotEqual(t, none, keep0)
	assert.NotEqual(t, keep0, keep2)

	withPinning := content()
	withPinning.Pinning = &domain.ReleasePinning{Keep: 2}
	release, err := domain.NewRelease("proj_1", withPinning, domain.ReleaseMetadata{})
	require.NoError(t, err)
	assert.Equal(t, keep2, release.ContentHash)
	assert.Equal(t, 2, release.PinningKeep())
}

func TestBoundRequestedRelease(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "rel_01KB3F7Y4Q2M8XVN", domain.BoundRequestedRelease("rel_01KB3F7Y4Q2M8XVN"))
	long := domain.BoundRequestedRelease(strings.Repeat("é", domain.MaxRequestedReleaseLength))
	assert.LessOrEqual(t, len(long), domain.MaxRequestedReleaseLength)
	assert.True(t, utf8.ValidString(long), "cut on a rune boundary")
	assert.True(t, utf8.ValidString(domain.BoundRequestedRelease("rel_\xff")))
}
