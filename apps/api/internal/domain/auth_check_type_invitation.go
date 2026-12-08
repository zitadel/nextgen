package domain

import "time"

// AuthChallengeInvitation is the in-flight invitation-redeem challenge.
type AuthChallengeInvitation struct {
	authChallenge
}

func (a *AuthChallengeInvitation) Type() AuthCheckType {
	return AuthCheckTypeInvitation
}

func (a *AuthChallengeInvitation) Payload() any {
	return nil
}

// SetAuthChallengeInvitation reconstructs a stored invitation challenge.
func SetAuthChallengeInvitation(id string, lastChallengedAt, lastFailedAt time.Time, failureCount uint16) *AuthChallengeInvitation {
	return &AuthChallengeInvitation{
		authChallenge: authChallenge{
			ID:               id,
			LastChallengedAt: lastChallengedAt,
			LastFailedAt:     lastFailedAt,
			FailureCount:     failureCount,
		},
	}
}

// AuthFactorInvitation records that a pending invitation was redeemed on the
// attempt. InvitationID identifies the invitation that stays pending until a
// credential mutation accepts it. Not credential-class.
type AuthFactorInvitation struct {
	InvitationID string `json:"invitation_id"`
	authFactor
}

func (a *AuthFactorInvitation) Type() AuthCheckType {
	return AuthCheckTypeInvitation
}

func (a *AuthFactorInvitation) Payload() any {
	return a
}

// SetAuthFactorInvitation reconstructs a stored invitation factor.
func SetAuthFactorInvitation(lastVerifiedAt time.Time) *AuthFactorInvitation {
	return &AuthFactorInvitation{
		authFactor: authFactor{
			LastVerifiedAt: lastVerifiedAt,
		},
	}
}

var (
	_ AuthChallenge = (*AuthChallengeInvitation)(nil)
	_ AuthFactor    = (*AuthFactorInvitation)(nil)
)
