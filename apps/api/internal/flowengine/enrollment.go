package flowengine

import "context"

// EnrollmentReader loads the durable sign-in factors a bound user can use.
// Kept off [SSOIdentityService]: SSO owns parked/link lifecycle, not credential
// inventory for adaptive steps.
type EnrollmentReader interface {
	// LoadEnrolledFactors returns password / passkey presence and every IdP
	// connection linked to the user. One call is the mock surface; the
	// implementation may fan out to storage underneath.
	LoadEnrolledFactors(ctx context.Context, projectID, userID string) (EnrolledFactors, error)
}

// EnrolledFactors is the durable sign-in inventory for one user.
type EnrolledFactors struct {
	Password            bool
	Passkey             bool
	LinkedConnectionIDs []string
}
