package harness

import (
	"fmt"
	"slices"
	"testing"

	"github.com/go-faster/jx"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestErrorCodesDecode holds the code vocabulary to the generated client: a
// code listed for an operation must be one the operation's per-status error
// types decode.
func TestErrorCodesDecode(t *testing.T) {
	decodeAny := func(decoders ...func(*jx.Decoder) error) func(code string) error {
		return func(code string) error {
			var last error
			for _, decode := range decoders {
				last = decode(jx.DecodeStr(fmt.Sprintf(`{"code":%q,"message":"m"}`, code)))
				if last == nil {
					return nil
				}
			}
			return last
		}
	}
	decoders := map[string]func(code string) error{
		OpCreateSignIn: decodeAny(
			new(api.CreateSignInBadRequest).Decode,
			new(api.CreateSignInConflict).Decode,
			new(api.CreateSignInForbidden).Decode,
			new(api.CreateSignInInternalServerError).Decode,
			new(api.CreateSignInNotFound).Decode,
			new(api.CreateSignInTooManyRequests).Decode,
			new(api.NotImplementedResponse).Decode,
			new(api.ServiceUnavailableResponse).Decode,
			new(api.UnauthorizedResponse).Decode,
		),
		OpVerifyPassword: decodeAny(
			new(api.NotImplementedResponse).Decode,
			new(api.ServiceUnavailableResponse).Decode,
			new(api.UnauthorizedResponse).Decode,
			new(api.VerifySignInBadRequest).Decode,
			new(api.VerifySignInConflict).Decode,
			new(api.VerifySignInForbidden).Decode,
			new(api.VerifySignInInternalServerError).Decode,
			new(api.VerifySignInNotFound).Decode,
			new(api.VerifySignInTooManyRequests).Decode,
		),
		OpGetUser: decodeAny(
			new(api.BadRequestResponse).Decode,
			new(api.GetUserForbidden).Decode,
			new(api.GetUserNotFound).Decode,
			new(api.InternalServerErrorResponse).Decode,
			new(api.NotImplementedResponse).Decode,
			new(api.ServiceUnavailableResponse).Decode,
			new(api.UnauthorizedResponse).Decode,
		),
	}
	for _, op := range Operations {
		codes := ErrorCodes(op)
		for _, hc := range harnessCodes {
			if !slices.Contains(codes, hc) {
				t.Errorf("%s: harness code %s missing", op, hc)
			}
		}
		for _, code := range codes {
			if slices.Contains(harnessCodes, code) {
				continue
			}
			if err := decoders[op](code); err != nil {
				t.Errorf("%s: code %q is not one the generated client decodes: %v", op, code, err)
			}
		}
		if decoders[op]("no.such_code") == nil {
			t.Errorf("%s: decoder accepts an unknown code; the test proves nothing", op)
		}
	}
	for _, want := range []string{"user.not_found", "auth.unauthorized"} {
		if !slices.Contains(ErrorCodes(OpGetUser), want) {
			t.Errorf("get_user vocabulary lacks %s", want)
		}
	}
}

func TestSubmetricsCoverTheVocabulary(t *testing.T) {
	subs := Submetrics()
	for _, want := range []string{
		"http_req_duration{op:get_user}",
		"nextgen_errors{op:get_user}",
		"nextgen_errors{op:get_user,status_class:4xx}",
		"nextgen_errors{op:get_user,code:user.not_found}",
		"nextgen_errors{op:create_sign_in,code:transport}",
		"nextgen_errors{op:verify_password,code:sign_in.refused}",
	} {
		if !slices.Contains(subs, want) {
			t.Errorf("submetrics lack %s", want)
		}
	}
	if len(subs) != len(slices.Compact(slices.Sorted(slices.Values(subs)))) {
		t.Error("submetrics contain duplicates")
	}
}
