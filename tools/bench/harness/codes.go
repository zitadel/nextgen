package harness

// StatusClasses is the status_class tag vocabulary: see OpError.StatusClass.
var StatusClasses = []string{"0", "2xx", "4xx", "5xx"}

// harnessCodes are the codes the harness assigns itself, for failures that
// carry no error-details body.
var harnessCodes = []string{CodeStepError, CodeUnexpectedResponse, CodeTransport}

// ErrorCodes is the code tag vocabulary of an operation: the error codes the
// generated client decodes for it, across the per-status error types of the
// operation, plus the harness's own. TestErrorCodesDecode holds the lists to
// the generated decoders.
func ErrorCodes(op string) []string {
	var codes []string
	switch op {
	case OpCreateFlow:
		codes = createFlowCodes
	case OpSubmitIdent, OpSubmitPassword:
		codes = submitFlowStepCodes
	case OpGetUser:
		codes = getUserCodes
	}
	return append(append([]string(nil), codes...), harnessCodes...)
}

var createFlowCodes = []string{
	"app.client_not_found",
	"att.invalid_request",
	"authreq.code_not_issued",
	"clientdoc.invalid",
	"clientdoc.not_admitted",
	"clientdoc.unavailable",
	"dep.not_found",
	"enc_key.decrypt_failed",
	"enc_key.encrypt_failed",
	"enc_key.not_found",
	"enc_key.unknown_alg",
	"evt.invalid",
	"flow.auth_request_invalid",
	"flow.consent_scopes_invalid",
	"flow.integrity",
	"flow.invalid_purpose",
	"flowdef.not_found",
	"flowdef.purpose_mismatch",
	"internal",
	"not_implemented",
	"proj.not_found",
	"proj.origin_not_allowed",
	"proj.preview_not_live",
	"rel.no_default",
	"rel.not_deployed",
	"rel.not_found",
	"rel.revoked",
	"req.invalid",
	"sess.not_found",
	"tkn.invalid",
	"tkn.invalid_tknid",
	"unavailable",
}

var submitFlowStepCodes = []string{
	"app.client_not_found",
	"att.already_handed_off",
	"att.invalid_state",
	"att.not_completed",
	"att.not_found",
	"att.proof_rejected",
	"att.stale_challenge",
	"authreq.code_not_issued",
	"clientdoc.invalid",
	"clientdoc.not_admitted",
	"clientdoc.unavailable",
	"dep.not_found",
	"enc_key.decrypt_failed",
	"enc_key.encrypt_failed",
	"enc_key.not_found",
	"enc_key.unknown_alg",
	"flow.cookie_expired",
	"flow.cookie_invalid",
	"flow.integrity",
	"flow.not_found",
	"flow.proof_invalid",
	"flow.restart_required",
	"flow.sso_user_schema_mismatch",
	"idp.endpoint_cleartext",
	"idp.endpoints_partial",
	"idp.protocol_block_missing",
	"idp.scopes_missing_openid",
	"internal",
	"not_implemented",
	"proj.last_owner",
	"proj.origin_not_allowed",
	"proj.preview_not_live",
	"rel.not_deployed",
	"rel.not_found",
	"rel.revoked",
	"tkn.invalid",
	"unavailable",
	"user.already_exists",
	"user.conflict",
	"user.not_found",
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
