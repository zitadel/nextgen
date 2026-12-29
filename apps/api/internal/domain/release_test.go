package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func pointers() []domain.ReleasePointer {
	return []domain.ReleasePointer{
		{
			Kind:       domain.ReleasePointerKindSchema,
			Handle:     "human-user",
			RevisionID: "https://example.com/schemas/default-human-user.json",
		},
		{
			Kind:       domain.ReleasePointerKindApplication,
			Handle:     "webshop",
			RevisionID: "apprev_01KWHG09JXA7F0N9WD3P2E4YM5",
		},
		{
			Kind:       domain.ReleasePointerKindBranding,
			Handle:     "default",
			RevisionID: "brnd_01KWH1P4MYS7F0N9WD3P2E4YM5",
		},
	}
}

// content holds the revisions [pointers] describes.
func content() domain.ReleaseContent {
	return domain.ReleaseContent{
		Schemas: []*domain.JSONSchema{
			{URL: "https://example.com/schemas/default-human-user.json", ObjectType: new("human-user")},
		},
		Applications: []*domain.Application{{RevisionID: "apprev_01KWHG09JXA7F0N9WD3P2E4YM5", Slug: "webshop"}},
		Branding:     &domain.Branding{ID: "brnd_01KWH1P4MYS7F0N9WD3P2E4YM5"},
	}
}

func TestNewRelease(t *testing.T) {
	t.Parallel()

	release, err := domain.NewRelease("proj_1", content(), domain.ReleaseMetadata{Message: new("initial import")})
	require.NoError(t, err)

	assert.Equal(t, "proj_1", release.ProjectID)
	assert.Empty(t, release.ID, "the dialect mints the id on insert")
	assert.Equal(t, domain.ReleaseContentHash(pointers()), release.ContentHash)

	// Sorted by (kind, handle), so the stored order is the hashed order and a
	// release read back compares equal to one built from the same set.
	assert.Equal(t, []domain.ReleasePointer{pointers()[1], pointers()[2], pointers()[0]}, release.Pointers)
}

func TestNewReleaseRejects(t *testing.T) {
	t.Parallel()

	duplicate := content()
	duplicate.Schemas = append(duplicate.Schemas, &domain.JSONSchema{URL: "sch_a_later_revision", ObjectType: new("human-user")})

	blankHandle := content()
	blankHandle.Applications[0].Slug = "  "

	blankRevision := content()
	blankRevision.Branding.ID = ""

	for name, given := range map[string]domain.ReleaseContent{
		"no revisions":            {},
		"the same resource twice": duplicate,
		"a blank handle":          blankHandle,
		"a blank revision id":     blankRevision,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := domain.NewRelease("proj_1", given, domain.ReleaseMetadata{})
			assert.ErrorIs(t, err, domain.ErrReleaseInvalid(nil, nil))
		})
	}
}

func TestNewReleasePinsPolicyByName(t *testing.T) {
	t.Parallel()

	withPolicy := content()
	withPolicy.Policies = []*domain.Policy{{ID: "pol_1", RevisionID: "polrev_1", Name: "password"}}

	release, err := domain.NewRelease("proj_1", withPolicy, domain.ReleaseMetadata{})
	require.NoError(t, err)
	assert.Contains(t, release.Pointers, domain.ReleasePointer{
		Kind:       domain.ReleasePointerKindPolicy,
		Handle:     "password",
		RevisionID: "polrev_1",
	})

	// One policy of each name: two revisions of it cannot be pinned together.
	withPolicy.Policies = append(withPolicy.Policies, &domain.Policy{ID: "pol_1", RevisionID: "polrev_2", Name: "password"})
	_, err = domain.NewRelease("proj_1", withPolicy, domain.ReleaseMetadata{})
	assert.ErrorIs(t, err, domain.ErrReleaseInvalid(nil, nil))
}

func TestNewReleaseRejectsSchemaWithoutObjectType(t *testing.T) {
	t.Parallel()

	unparsed := content()
	unparsed.Schemas[0].ObjectType = nil

	_, err := domain.NewRelease("proj_1", unparsed, domain.ReleaseMetadata{})
	assert.ErrorIs(t, err, domain.ErrReleaseRevisionUnpinnable(nil))
}

// TestReleaseContentHashIsGolden pins the canonical form. The hash is the
// idempotency key of every release ever written, so changing how it is derived
// silently re-creates releases that already exist — this literal is what makes
// such a change fail loudly instead.
func TestReleaseContentHashIsGolden(t *testing.T) {
	t.Parallel()

	assert.Equal(t,
		"fb79b22a954615524624a8663ee64810f326ebb73ebe79c8b2ce2724c2ee7a35",
		domain.ReleaseContentHash(pointers()))
}

func TestReleaseContentHashIgnoresMetadata(t *testing.T) {
	t.Parallel()

	bare, err := domain.NewRelease("proj_1", content(), domain.ReleaseMetadata{})
	require.NoError(t, err)

	annotated, err := domain.NewRelease("proj_1", content(), domain.ReleaseMetadata{
		Message:  new("a different message entirely"),
		GitSHA:   new("4a5b6c7d8e9f0a1b2c3d4e5f60718293a4b5c6d7"),
		GitDirty: true,
	})
	require.NoError(t, err)

	assert.Equal(t, bare.ContentHash, annotated.ContentHash,
		"re-submitting the same revisions under a new message must resolve to the same release")
}

func TestReleaseContentHashIgnoresInputOrder(t *testing.T) {
	t.Parallel()

	shuffled := pointers()
	shuffled[0], shuffled[2] = shuffled[2], shuffled[0]

	assert.Equal(t, domain.ReleaseContentHash(pointers()), domain.ReleaseContentHash(shuffled))
}

// TestReleaseContentHashSeparatesFields guards the length-prefixed preimage. A
// naive concatenation would hash these two sets identically, since moving a
// character across the handle/revision boundary leaves the joined bytes equal.
func TestReleaseContentHashSeparatesFields(t *testing.T) {
	t.Parallel()

	left := []domain.ReleasePointer{
		{Kind: domain.ReleasePointerKindSchema, Handle: "ab", RevisionID: "cd"},
	}
	right := []domain.ReleasePointer{
		{Kind: domain.ReleasePointerKindSchema, Handle: "a", RevisionID: "bcd"},
	}

	assert.NotEqual(t, domain.ReleaseContentHash(left), domain.ReleaseContentHash(right))
}

func TestReleasePins(t *testing.T) {
	release := &domain.Release{Pointers: []domain.ReleasePointer{
		{Kind: domain.ReleasePointerKindSchema, Handle: "human-user", RevisionID: "sch_1"},
		{Kind: domain.ReleasePointerKindApplication, Handle: "webshop", RevisionID: "apprev_1"},
		{Kind: domain.ReleasePointerKindApplication, Handle: "intranet", RevisionID: "apprev_2"},
	}}

	assert.Equal(t, domain.ReleasePins{
		"webshop":  {Kind: domain.ReleasePointerKindApplication, Handle: "webshop", RevisionID: "apprev_1"},
		"intranet": {Kind: domain.ReleasePointerKindApplication, Handle: "intranet", RevisionID: "apprev_2"},
	}, release.Pins(domain.ReleasePointerKindApplication))
	assert.Empty(t, release.Pins(domain.ReleasePointerKindBranding))
}
