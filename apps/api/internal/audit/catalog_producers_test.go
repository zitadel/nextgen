package audit_test

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

// livePathBProducers maps every active Path B catalog event_type to the
// package that emits it. Update when wiring a new producer or narrowing the
// catalog. Path A (request.api) is owned by this audit package middleware.
var livePathBProducers = map[domain.EventType]string{
	domain.EventTypeAuthFactorPasskeyRemoved:           "internal/service",
	domain.EventTypeAuthFactorPasskeyRenamed:           "internal/service",
	domain.EventTypeProjectCreated:                     "internal/service",
	domain.EventTypeProjectUpdated:                     "internal/service",
	domain.EventTypeProjectDeleted:                     "internal/service",
	domain.EventTypeUserDeactivated:                    "internal/service",
	domain.EventTypeAuthConsentGranted:                 "internal/service",
	domain.EventTypeAuthRequestRefused:                 "internal/service",
	domain.EventTypeClaimChallengeCreated:              "internal/service",
	domain.EventTypeClaimCompleted:                     "internal/service",
	domain.EventTypeUserCreated:                        "internal/service",
	domain.EventTypeUserCreateFailed:                   "internal/service",
	domain.EventTypeUserUpdated:                        "internal/service",
	domain.EventTypeUserDeleted:                        "internal/service",
	domain.EventTypeTeamCreated:                        "internal/service",
	domain.EventTypeTeamUpdated:                        "internal/service",
	domain.EventTypeTeamDeactivated:                    "internal/service",
	domain.EventTypeTeamMembershipUpdated:              "internal/service",
	domain.EventTypeAuthTokenIssued:                    "internal/service",
	domain.EventTypeAuthTokenRevoked:                   "internal/service",
	domain.EventTypeSessionEstablished:                 "internal/service",
	domain.EventTypeSessionDeleted:                     "internal/service",
	domain.EventTypeSessionExpired:                     "internal/service",
	domain.EventTypeSignupChallengeIssued:              "internal/service",
	domain.EventTypeSignupChallengeConsumed:            "internal/service",
	domain.EventTypeAuthAttemptCreated:                 "internal/service",
	domain.EventTypeAuthAttemptHandedOff:               "internal/service",
	domain.EventTypeAuthCheckFailed:                    "internal/service",
	domain.EventTypeAuthCheckSucceeded:                 "internal/service",
	domain.EventTypeAuthRequestCreated:                 "internal/service",
	domain.EventTypeAuthRequestExchangeFailed:          "internal/service",
	domain.EventTypeAuthSSOAuthorizationFailed:         "internal/service",
	domain.EventTypeAuthSSOExchangeSucceeded:           "internal/service",
	domain.EventTypeAuthSSOExchangeFailed:              "internal/service",
	domain.EventTypeFlowdefCreated:                     "internal/service",
	domain.EventTypeSchemaCreated:                      "internal/service",
	domain.EventTypeBrandingCreated:                    "internal/service",
	domain.EventTypeOAuthSettingsCreated:               "internal/service",
	domain.EventTypePolicyCreated:                      "internal/service",
	domain.EventTypePolicyUpdated:                      "internal/service",
	domain.EventTypePolicyEvaluateDenied:               "internal/service",
	domain.EventTypePolicyEvaluateAllowed:              "internal/service",
	domain.EventTypeReleaseCreated:                     "internal/service",
	domain.EventTypeReleaseRevoked:                     "internal/service",
	domain.EventTypeApplicationCreated:                 "internal/service",
	domain.EventTypeApplicationUpdated:                 "internal/service",
	domain.EventTypeApplicationClientSecretRotated:     "internal/service",
	domain.EventTypeIDPCreated:                         "internal/service",
	domain.EventTypeIDPUpdated:                         "internal/service",
	domain.EventTypeIDPIdentityLinkCreated:             "internal/service",
	domain.EventTypeIDPIdentityLinkDeleted:             "internal/service",
	domain.EventTypeDeploymentCreated:                  "internal/service",
	domain.EventTypeOriginAdded:                        "internal/service",
	domain.EventTypeOriginRemoved:                      "internal/service",
	domain.EventTypeVariableSet:                        "internal/service",
	domain.EventTypeVariableRemoved:                    "internal/service",
	domain.EventTypePreviewRemoved:                     "internal/service",
	domain.EventTypeRoleAssignmentCreated:              "internal/service",
	domain.EventTypeInvitationCreated:                  "internal/service",
	domain.EventTypeInvitationCancelled:                "internal/service",
	domain.EventTypeInvitationAccepted:                 "internal/service",
	domain.EventTypeInvitationRejected:                 "internal/service",
	domain.EventTypeRoleAssignmentDeleted:              "internal/service",
	domain.EventTypeAuthzDelegationCreated:             "internal/service",
	domain.EventTypeAuthzDelegationRevoked:             "internal/service",
	domain.EventTypeAuthFactorPasswordSet:              "internal/service",
	domain.EventTypeAuthFactorPasskeyEnrolled:          "internal/service",
	domain.EventTypeAuthFactorPasskeyEnrollmentRefused: "internal/service",
	domain.EventTypeWebhookCreated:                     "internal/service",
	domain.EventTypeWebhookUpdated:                     "internal/service",
	domain.EventTypeWebhookDeleted:                     "internal/service",
	domain.EventTypeWebhookSecretRotated:               "internal/service",
	domain.EventTypeWebhookDisabled:                    "internal/service",
	domain.EventTypeRequestAPI:                         "internal/audit",
}

func TestCatalogPathBTypesHaveProducers(t *testing.T) {
	t.Parallel()
	_, filename, _, ok := runtime.Caller(0)
	require.True(t, ok)
	root := filepath.Clean(filepath.Join(filepath.Dir(filename), "../../../.."))
	catalogPath := filepath.Join(root, "docs/design/api/events-catalog.md")
	raw, err := os.ReadFile(catalogPath)
	require.NoError(t, err)

	active := string(raw)
	// Retired types keep their domain constant for stored rows but have no
	// producer; Deferred types have neither yet.
	if i := strings.Index(active, "## Retired"); i >= 0 {
		active = active[:i]
	}
	// Backtick-quoted dotted names in active Path A/B sections (event_type values).
	re := regexp.MustCompile("`([a-z][a-z0-9_]*\\.[a-z0-9_.]+)`")
	catalogTypes := map[domain.EventType]struct{}{}
	for _, m := range re.FindAllStringSubmatch(active, -1) {
		catalogTypes[domain.EventType(m[1])] = struct{}{}
	}
	require.NotEmpty(t, catalogTypes)

	for et := range catalogTypes {
		_, ok := livePathBProducers[et]
		assert.Truef(t, ok, "catalog event_type %q has no livePathBProducers entry", et)
	}
	for et, pkg := range livePathBProducers {
		_, ok := catalogTypes[et]
		assert.Truef(t, ok, "producer allowlist entry %q (%s) missing from active catalog", et, pkg)
	}

	// The types a webhook may subscribe to are the ones with a producer.
	written := domain.WrittenEventTypes()
	assert.Len(t, written, len(livePathBProducers))
	for _, et := range written {
		_, ok := livePathBProducers[et]
		assert.Truef(t, ok, "domain.WrittenEventTypes lists %q, which has no producer", et)
	}
}
