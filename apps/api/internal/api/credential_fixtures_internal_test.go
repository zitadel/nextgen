package api

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
)

// testPlatformIssuer is the issuer of the platform's access tokens in the
// security handler's tests (stubAccessTokens).
const testPlatformIssuer = "https://zitadel.example/oauth/" + "proj_platform"

// testProject is the project the sealed credentials of the security
// handler's tests name, when the test does not care which.
const testProject = "project-1"

// sealedFixture has the shape of a token project seals (ADR 103 §5): five
// parts, the first a protected header naming project. Nothing in it decrypts;
// the test's token service answers for it.
func sealedFixture(project string) string {
	header := map[string]string{"alg": "A256GCMKW", "enc": "A256GCM", "kid": "enc_key_test"}
	if project != "" {
		header[domain.JWEHeaderProject] = project
	}
	return segment(header) + ".key.iv.ciphertext.tag"
}

// signedFixture has the shape of a signed token whose claims name issuer.
// Its signature is never checked; the test's verifier answers for it.
func signedFixture(issuer string) string {
	return strings.Join([]string{
		segment(map[string]string{"alg": "EdDSA", "typ": "at+jwt"}),
		segment(map[string]string{"iss": issuer}),
		"signature",
	}, ".")
}

func segment(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// rawBearer and rawCookie are sealed credentials of testProject, as a client
// sends them; the test's token service answers for each.
var (
	rawBearer = sealedFixture(testProject)
	rawCookie = sealedFixture(testProject)
)
