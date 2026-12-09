package flowengine

import (
	"fmt"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
)

// passkeyChallengeParams issues an assertion with the request's relying party.
func passkeyChallengeParams(pc *processCtx, _ domain.FlowResolvedFields) (ChallengeParams, error) {
	rp := pc.in.PasskeyRP
	if rp == nil {
		return nil, fmt.Errorf("%w: passkey relying-party params missing", domain.ErrFlowIntegrity())
	}
	return PasskeyChallengeParams{
		RPID:             rp.RPID,
		RPOrigins:        rp.Origins,
		UserVerification: passkeyDefaultUserVerification,
		UserSchemaURL:    pc.state.UserSchemaURL,
	}, nil
}

// passkeyRegistrationChallengeParams issues a creation challenge for the
// flow's user, labelled with the collected identifier.
func passkeyRegistrationChallengeParams(pc *processCtx, fields domain.FlowResolvedFields) (ChallengeParams, error) {
	rp := pc.in.PasskeyRP
	if rp == nil {
		return nil, fmt.Errorf("%w: passkey relying-party params missing", domain.ErrFlowIntegrity())
	}
	username, displayName := passkeyRegistrationDisplay(fields, pc.state.CollectedData.UserData)
	return PasskeyRegistrationChallengeParams{
		UserID:      pc.state.CollectedData.UserID,
		Username:    username,
		DisplayName: displayName,
		RPID:        rp.RPID,
		RPOrigins:   rp.Origins,
	}, nil
}

func passkeyRegistrationDisplay(resolved domain.FlowResolvedFields, collected map[string]any) (string, string) {
	_, _, value, ok := FindCollectedFieldByChallenge(resolved.Fields, collected, domain.FlowFieldChallengeIdentifier)
	if !ok {
		return "", ""
	}
	svalue, _ := value.(string)
	label := strings.TrimSpace(svalue)
	if label == "" {
		return "", ""
	}
	return label, label
}
