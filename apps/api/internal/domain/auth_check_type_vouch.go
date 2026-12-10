package domain

// AuthFactorVouch records that an application's server vouched for the
// attempt's user: which client vouched and which identity link resolved the
// user. It carries none of the claims the application sent.
type AuthFactorVouch struct {
	// ClientID is the client_id of the confidential client that vouched.
	ClientID string `json:"client_id"`
	// LinkID is the `app:<slug>` identity link that names the user.
	LinkID string `json:"link_id"`
	authFactor
}

func (a *AuthFactorVouch) Type() AuthCheckType { return AuthCheckTypeVouch }

func (a *AuthFactorVouch) Payload() any { return a }

var _ AuthFactor = (*AuthFactorVouch)(nil)
