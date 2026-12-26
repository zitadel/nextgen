package harness

// StatusClasses is the status_class tag vocabulary: see OpError.StatusClass.
var StatusClasses = []string{"0", "2xx", "4xx", "5xx"}

// harnessCodes are the codes the harness assigns itself, for failures that
// carry no error-details body.
var harnessCodes = []string{CodeUnexpectedResponse, CodeTransport}

// ErrorCodes is the code tag vocabulary of an operation: the error codes the
// generated client decodes for it, across the per-status error types of the
// operation, plus the harness's own. TestErrorCodesDecode holds the lists to
// the generated decoders.
func ErrorCodes(op string) []string {
	var codes []string
	switch op {
	case OpCreateSignIn, OpVerifyPassword:
		codes = signInCodes
	case OpGetUser:
		codes = getUserCodes
	}
	return append(append([]string(nil), codes...), harnessCodes...)
}

// signInCodes are the codes both sign-in calls answer with. The provider's and
// the sign-up's are left out: a journey with a password meets neither.
var signInCodes = []string{
	"att.already_handed_off",
	"att.invalid_request",
	"att.invalid_state",
	"att.not_completed",
	"att.not_found",
	"att.stale_challenge",
	"att.unmet_authentication_requirements",
	"auth.project_mismatch",
	"auth.unauthorized",
	"conn.not_found",
	"dep.not_found",
	"enc_key.decrypt_failed",
	"enc_key.encrypt_failed",
	"enc_key.not_found",
	"enc_key.unknown_alg",
	"evt.invalid",
	"internal",
	"not_implemented",
	"origin.invalid",
	"proj.mismatch",
	"proj.not_found",
	"proj.origin_not_allowed",
	"proj.preview_not_live",
	"rel.no_default",
	"rel.not_deployed",
	"rel.not_found",
	"rel.revoked",
	"req.invalid",
	"sess.exchange_conflict",
	"sess.invalid_handoff_token",
	"sess.token_creation_failed",
	"sign_in.action_not_supported",
	"sign_in.method_not_allowed",
	"sign_in.refused",
	"tkn.invalid",
	"unavailable",
	"user.not_found",
	"user.password_hashing_busy",
}

var getUserCodes = []string{
	"auth.scope_insufficient",
	"auth.unauthorized",
	"internal",
	"not_implemented",
	"req.invalid",
	"unavailable",
	"user.not_found",
	"user.permission_denied",
}
