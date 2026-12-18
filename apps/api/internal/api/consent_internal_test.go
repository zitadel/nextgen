package api

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// listMineConsentService records the release each consent list runs under.
type listMineConsentService struct {
	service.ConsentService
	resolutions []*service.RuntimeResolution
}

func (s *listMineConsentService) ListMine(ctx context.Context, _ service.ListMyConsentsInput) ([]*domain.Consent, string, error) {
	s.resolutions = append(s.resolutions, service.RuntimeResolutionFromContext(ctx))
	return nil, "", nil
}

// A consent list names its clients under the project's primary release, so the
// names it carries are the ones the live release pins.
func TestListMyConsents_ReadsUnderThePrimaryRelease(t *testing.T) {
	t.Parallel()

	const projectID = "proj_1"
	pool, _ := newPrimaryRuntimePool(t, projectID, &domain.Release{ID: "rel_1", ProjectID: projectID})
	consents := &listMineConsentService{}
	h := &Handler{runtime: service.NewRuntimeResolver(service.NewPool(pool)), consentService: consents}

	_, err := h.ListMyConsents(selfSessionContext(projectID, "user_1"), api.ListMyConsentsParams{ProjectID: projectID})

	require.NoError(t, err)
	requireReleasedUnder(t, consents.resolutions, "rel_1")
}
