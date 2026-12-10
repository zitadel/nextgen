package service

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestUndoTarget(t *testing.T) {
	t.Parallel()
	deploy := func(id, release string) *domain.Deployment {
		return &domain.Deployment{ID: id, ReleaseID: release, OriginKind: domain.DeploymentOriginKindPrimary,
			Metadata: domain.DeploymentMetadata{Reason: domain.DeploymentReasonDeploy}}
	}
	undo := func(id, release, to string) *domain.Deployment {
		d := deploy(id, release)
		d.Metadata.Reason = domain.DeploymentReasonRollback
		d.Metadata.RollbackTo = &to
		return d
	}
	preview := func(id, release string) *domain.Deployment {
		d := deploy(id, release)
		d.OriginKind = domain.DeploymentOriginKindPreview
		return d
	}

	for _, tc := range []struct {
		name string
		// history is newest first, as the deployments list answers.
		history []*domain.Deployment
		want    string
	}{
		{
			name:    "one change back",
			history: []*domain.Deployment{deploy("d2", "v2"), deploy("d1", "v1")},
			want:    "d1",
		},
		{
			name:    "nothing before the first change",
			history: []*domain.Deployment{deploy("d1", "v1")},
		},
		{
			name:    "a second undo continues from where the first went back to",
			history: []*domain.Deployment{undo("d4", "v2", "d2"), deploy("d3", "v3"), deploy("d2", "v2"), deploy("d1", "v1")},
			want:    "d1",
		},
		{
			name:    "an origin change after a change is no change of its own",
			history: []*domain.Deployment{deploy("d3", "v2"), deploy("d2", "v2"), deploy("d1", "v1")},
			want:    "d1",
		},
		{
			name:    "an origin change after an undo does not undo the undo",
			history: []*domain.Deployment{deploy("d4", "v1"), undo("d3", "v1", "d1"), deploy("d2", "v2"), deploy("d1", "v1")},
		},
		{
			name:    "an origin change after an undo continues from where it went back to",
			history: []*domain.Deployment{deploy("d5", "v2"), undo("d4", "v2", "d2"), deploy("d3", "v3"), deploy("d2", "v2"), deploy("d1", "v1")},
			want:    "d1",
		},
		{
			name:    "a change back to an earlier config is a change",
			history: []*domain.Deployment{deploy("d3", "v1"), deploy("d2", "v2"), deploy("d1", "v1")},
			want:    "d2",
		},
		{
			name:    "a preview is not the login config",
			history: []*domain.Deployment{deploy("d3", "v2"), preview("p1", "v9"), deploy("d1", "v1")},
			want:    "d1",
		},
		{
			name:    "an undo whose target left the history has nothing to go back to",
			history: []*domain.Deployment{undo("d2", "v1", "gone"), deploy("d1", "v1")},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := undoTarget(tc.history, tc.history[0])
			if tc.want == "" {
				assert.Nil(t, got)
				return
			}
			if assert.NotNil(t, got) {
				assert.Equal(t, tc.want, got.ID)
			}
		})
	}
}
