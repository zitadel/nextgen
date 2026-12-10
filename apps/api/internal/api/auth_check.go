package api

import (
	"encoding/base64"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
)

func checksToAPI(checks []domain.AuthCheck) ([]api.CompletedFactor, []api.ChallengeResponse) {
	factors := make([]api.CompletedFactor, 0, len(checks))
	challenges := make([]api.ChallengeResponse, 0, len(checks))
	for _, check := range checks {
		// A check the attempt API cannot take (an email code) is not
		// shown on it either: the login flow runs it.
		switch c := check.(type) {
		case domain.AuthFactor:
			if checkTypeToAPI(c.Type()) != "" {
				factors = append(factors, factorToAPI(c))
			}
		case domain.AuthChallenge:
			if checkTypeToChallengeMethod(c.Type()) != "" {
				challenges = append(challenges, *challengeToAPI(c))
			}
		}
	}
	return factors, challenges
}

func factorToAPI(factor domain.AuthFactor) api.CompletedFactor {
	resp := api.CompletedFactor{
		Method:     checkTypeToAPI(factor.Type()),
		VerifiedAt: factor.GetLastVerifiedAt(),
		Payload:    factorPayloadToAPI(factor),
	}
	return resp
}

func factorPayloadToAPI(factor domain.AuthFactor) api.OptCompletedFactorPayload {
	switch f := factor.(type) {
	case *domain.AuthFactorUser:
		return api.NewOptCompletedFactorPayload(api.CompletedFactorPayload{
			Type: api.IdentifierFactorPayloadCompletedFactorPayload,
			IdentifierFactorPayload: api.IdentifierFactorPayload{
				Method: api.IdentifierFactorPayloadMethodIdentifier,
				UserID: api.UserID(f.UserID),
			},
		})
	case *domain.AuthFactorPassword:
		return api.NewOptCompletedFactorPayload(api.CompletedFactorPayload{
			Type:                  api.PasswordFactorPayloadCompletedFactorPayload,
			PasswordFactorPayload: api.PasswordFactorPayload{Method: api.PasswordFactorPayloadMethodPassword},
		})
	case *domain.AuthFactorPasskey:
		return api.NewOptCompletedFactorPayload(api.CompletedFactorPayload{
			Type: api.PasskeyFactorPayloadCompletedFactorPayload,
			PasskeyFactorPayload: api.PasskeyFactorPayload{
				Method:                  api.PasskeyFactorPayloadMethodPasskey,
				CredentialID:            base64.RawURLEncoding.EncodeToString(f.CredentialID),
				UserVerified:            f.UserVerified,
				BackupEligible:          api.NewOptBool(f.BackupEligible),
				BackupState:             api.NewOptBool(f.BackupState),
				AuthenticatorAttachment: api.OptPasskeyFactorPayloadAuthenticatorAttachment{},
			},
		})
	case *domain.AuthFactorPasskeyRegistration:
		// A completed enrollment renders as a passkey factor: creating the
		// credential proved possession just like an assertion would.
		return api.NewOptCompletedFactorPayload(api.CompletedFactorPayload{
			Type: api.PasskeyFactorPayloadCompletedFactorPayload,
			PasskeyFactorPayload: api.PasskeyFactorPayload{
				Method:                  api.PasskeyFactorPayloadMethodPasskey,
				CredentialID:            f.CredentialID,
				UserVerified:            f.UserVerified,
				BackupEligible:          api.NewOptBool(f.BackupEligible),
				BackupState:             api.NewOptBool(f.BackupState),
				AuthenticatorAttachment: api.OptPasskeyFactorPayloadAuthenticatorAttachment{},
			},
		})
	case *domain.AuthFactorSSO:
		// No payload: the connection and link ids stay server-side.
		return api.OptCompletedFactorPayload{}
	case *domain.AuthFactorVouch:
		// No payload: the client and link ids stay server-side.
		return api.OptCompletedFactorPayload{}
	}
	return api.OptCompletedFactorPayload{}
}

func requiredFactorsToAPI(checks []domain.AuthCheckType) []api.FactorMethod {
	factors := make([]api.FactorMethod, len(checks))
	for i, check := range checks {
		factors[i] = checkTypeToAPI(check)
	}
	return factors
}

// checkTypeToAPI maps a check type's class to its wire method: enrollment is
// passkey-class on the wire, the distinct check type is internal bookkeeping.
func checkTypeToAPI(check domain.AuthCheckType) api.FactorMethod {
	switch check.Class() {
	case domain.AuthCheckTypeUser:
		return api.FactorMethodIdentifier
	case domain.AuthCheckTypePassword:
		return api.FactorMethodPassword
	case domain.AuthCheckTypePasskey:
		return api.FactorMethodPasskey
	case domain.AuthCheckTypeSSO:
		return api.FactorMethodSSO
	case domain.AuthCheckTypeVouch:
		return api.FactorMethodVouch
	case domain.AuthCheckTypeTOTP:
		return api.FactorMethodTotp
	default:
		return ""
	}
}

// checkTypeToChallengeMethod is [checkTypeToAPI] for challenges. An sso check
// is never an [domain.AuthChallenge], so the challenge enum leaves it out.
func checkTypeToChallengeMethod(check domain.AuthCheckType) api.ChallengeMethod {
	switch check.Class() {
	case domain.AuthCheckTypeUser:
		return api.ChallengeMethodIdentifier
	case domain.AuthCheckTypePassword:
		return api.ChallengeMethodPassword
	case domain.AuthCheckTypePasskey:
		return api.ChallengeMethodPasskey
	default:
		return ""
	}
}
