package auth

import (
	"go.zitadel.com/auth/authorize"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/session"
)

// ZitadelParts are the replaceable parts after all options, before the fixed
// parts are built from them. A decorator can wrap any of them.
type ZitadelParts struct {
	// Issuer is the configured issuer, for information. A change has no effect.
	Issuer        identifier.ZitadelIssuer
	Services      port.ZitadelServices
	Credential    credential.ZitadelCredential
	SessionSource session.ZitadelUserSessionSource
	Dialect       dialect.ZitadelDialect
	// Decider and TokenVerifier are nil unless an option sets them.
	Decider        permission.ZitadelDecider
	TokenVerifier  dialect.ZitadelTokenVerifier
	LoginHooks     []login.ZitadelLoginHook
	AuthorizeSteps []authorize.ZitadelAuthorizeStep
	Algorithms     jose.ZitadelStandardAlgorithms
}
