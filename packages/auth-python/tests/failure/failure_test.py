import json
import time

import pytest

from zitadel_auth.failure.failure import (
    ZitadelAuthError,
    ZitadelChallenge,
    ZitadelErrorCode,
    ZitadelProblem,
)

_ERRORS_DATA = {
    "codes": [
        {
            "code": "assurance_required",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "The login is too weak or too old for the rule (RFC 9470). The rule needs "
            "mfa, an acr value, or a login that is newer than maxAgeSeconds. For mfa, "
            "the acr of the login must be one of mfaAcrValues, or the amr claim must "
            "contain mfa (RFC 8176)",
            "guard": {"status": 401, "challenge": "insufficient_user_authentication"},
        },
        {
            "code": "callback_invalid",
            "temporary": False,
            "httpStatus": 400,
            "meaning": "The login answer does not match a login attempt: unknown or used state, "
            "an attempt older than 10 minutes, or no code",
            "guard": {"status": 400},
        },
        {
            "code": "config_invalid",
            "temporary": False,
            "httpStatus": 500,
            "meaning": "A setting or a part is wrong or missing, or a question about an object "
            "has no decider. field names the value",
            "guard": {"status": 500},
        },
        {
            "code": "credential_failed",
            "temporary": True,
            "httpStatus": 503,
            "meaning": "A signer or a key service of the application failed, so the library "
            "cannot prove the identity of the application",
            "guard": {"status": 503, "retryAfterSeconds": 5},
        },
        {
            "code": "issuer_mismatch",
            "temporary": False,
            "httpStatus": 400,
            "meaning": "The metadata or the login answer names another issuer (RFC 9207)",
            "guard": {"status": 400},
        },
        {
            "code": "issuer_not_allowed",
            "temporary": False,
            "httpStatus": 500,
            "meaning": "An MCP server names a login server that the application does not accept",
            "guard": {"status": 500},
        },
        {
            "code": "login_refused",
            "temporary": False,
            "httpStatus": 403,
            "meaning": "ZITADEL refused the login, such as with access_denied or invalid_scope, "
            "or the login hook refused it",
            "guard": {"status": 403},
        },
        {
            "code": "login_required",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "There is no session, or it ended. loginUrl starts a new login",
            "guard": {"status": 401},
        },
        {
            "code": "permission_missing",
            "temporary": False,
            "httpStatus": 403,
            "meaning": "The caller lacks a scope, a role or a team, the caller is of the wrong "
            "kind, or the decider said no",
            "guard": {"status": 403, "challenge": "insufficient_scope"},
        },
        {
            "code": "proof_invalid",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "A DPoP proof or an HTTP signature does not match the token or the request",
            "guard": {"status": 401},
        },
        {
            "code": "proof_limit_reached",
            "temporary": True,
            "httpStatus": 429,
            "meaning": "One user and client hold too many unexpired proofs",
            "guard": {"status": 429, "retryAfterSeconds": 5},
        },
        {
            "code": "proof_repeated",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "A proof or a message was already used",
            "guard": {"status": 401},
        },
        {
            "code": "renewal_refused",
            "temporary": False,
            "httpStatus": 500,
            "meaning": "ZITADEL refused the renewal of a session. ZITADEL v4 sends "
            "invalid_request for this, and the library treats it like invalid_grant",
            "guard": {"status": 500},
        },
        {
            "code": "server_refused",
            "temporary": False,
            "httpStatus": 502,
            "meaning": "The server refused a standard that the application uses, such as PAR or a "
            "client credential, or its metadata lacks a required address. The library "
            "never retries with less security",
            "guard": {"status": 502},
        },
        {
            "code": "server_unavailable",
            "temporary": True,
            "httpStatus": 503,
            "meaning": "The server did not answer in time, the network failed, or the server "
            "answered 429 or 5xx",
            "guard": {"status": 503, "retryAfterSeconds": 5},
        },
        {
            "code": "session_too_large",
            "temporary": False,
            "httpStatus": 500,
            "meaning": "The sealed session is larger than a browser accepts in a cookie. The "
            "application must keep the session in a store with ZitadelStoredSession",
            "guard": {"status": 500},
        },
        {
            "code": "store_unavailable",
            "temporary": True,
            "httpStatus": 503,
            "meaning": "The session store, the cache or the locker failed",
            "guard": {"status": 503, "retryAfterSeconds": 5},
        },
        {
            "code": "token_expired",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "The token is no longer valid in time, also after leeway",
            "guard": {"status": 401, "challenge": "invalid_token"},
        },
        {
            "code": "token_invalid",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "The signature, the issuer, the audience, the kind or the algorithm of the "
            "token is wrong, or the token cannot be opened",
            "guard": {"status": 401, "challenge": "invalid_token"},
        },
        {
            "code": "try_again",
            "temporary": True,
            "httpStatus": 503,
            "meaning": "Another worker renews the same session at this moment, or the rule of "
            "FR-028 applies after a refused renewal. The same request can work a "
            "moment later",
            "guard": {"status": 503, "retryAfterSeconds": 5},
        },
        {
            "code": "webhook_invalid",
            "temporary": False,
            "httpStatus": 401,
            "meaning": "The signature or the time of a webhook from ZITADEL is wrong",
            "guard": {"status": 401},
        },
    ]
}

_CHALLENGE = {
    "build": [
        {"challenge": {}, "header": "Bearer"},
        {
            "challenge": {
                "error": "insufficient_scope",
                "scope": ["a", "b"],
                "resourceMetadata": "https://api.example.com/.well-known/oauth-protected-resource",
            },
            "header": 'Bearer error="insufficient_scope", scope="a b", '
            'resource_metadata="https://api.example.com/.well-known/oauth-protected-resource"',
        },
        {
            "challenge": {
                "error": "insufficient_user_authentication",
                "acrValues": ["mfa"],
                "maxAgeSeconds": 300,
            },
            "header": 'Bearer error="insufficient_user_authentication", acr_values="mfa", '
            "max_age=300",
        },
    ],
    "read": [
        {"headers": ["Bearer"], "found": True, "challenge": {}},
        {"headers": ['Basic realm="x"'], "found": False},
        {
            "headers": ['bearer error="invalid_token", error_description="a \\"quoted\\", text"'],
            "found": True,
            "challenge": {"error": "invalid_token", "errorDescription": 'a "quoted", text'},
        },
        {
            "headers": [
                "Basic x",
                'Bearer scope="a b", resource_metadata="https://m.example.com/x", max_age="0"',
            ],
            "found": True,
            "challenge": {
                "scope": ["a", "b"],
                "resourceMetadata": "https://m.example.com/x",
                "maxAgeSeconds": 0,
            },
        },
        {
            "headers": ['DPoP error="use_dpop_nonce"'],
            "found": True,
            "challenge": {"error": "use_dpop_nonce"},
        },
    ],
}

_ERRORS = _ERRORS_DATA["codes"]
_NAMES = {
    "errorDescription": "error_description",
    "acrValues": "acr_values",
    "maxAgeSeconds": "max_age_seconds",
    "resourceMetadata": "resource_metadata",
}


def _challenge(fields: dict) -> ZitadelChallenge:
    values = {_NAMES.get(k, k): tuple(v) if isinstance(v, list) else v for k, v in fields.items()}
    return ZitadelChallenge(**values)


def test_ErrorVectors() -> None:
    assert {case["code"] for case in _ERRORS} == {str(code) for code in ZitadelErrorCode}
    for case in _ERRORS:
        error = ZitadelAuthError(case["code"])
        assert (error.temporary, error.http_status) == (case["temporary"], case["httpStatus"])


@pytest.mark.parametrize("case", _CHALLENGE["build"])
def test_ChallengeVectors(case: dict) -> None:
    assert str(_challenge(case["challenge"])) == case["header"]


@pytest.mark.parametrize("case", _CHALLENGE["read"])
def test_ParseChallengeWithoutBearer(case: dict) -> None:
    found = ZitadelChallenge.parse(case["headers"])
    assert (found is not None) == case["found"]
    if found is not None:
        assert found == _challenge({"scheme": found.scheme, **case["challenge"]}), case["headers"]


def test_Codes() -> None:
    for code in ZitadelErrorCode:
        assert str(ZitadelAuthError(code)) == str(code)


def test_ErrorMatchesCodeAndCause() -> None:
    cause = OSError("down")
    error = ZitadelAuthError("server_unavailable", cause=cause)
    assert ZitadelAuthError.has_code(error, "server_unavailable")
    assert not ZitadelAuthError.has_code(error, "try_again")
    assert error.__cause__ is cause and error.cause is cause


def test_ErrorMessageHidesServerDescription() -> None:
    error = ZitadelAuthError("server_refused", server_error="x", server_description="secret-detail")
    assert "secret-detail" not in f"{error} {error!r}"


def test_CodeOf() -> None:
    assert ZitadelAuthError.has_code(ZitadelAuthError("try_again"))
    assert not ZitadelAuthError.has_code(ValueError("x"))


def test_ChallengeRoundTrip() -> None:
    one = ZitadelChallenge(scope=("a", "b"), max_age_seconds=5, error_description='q"\\x')
    assert ZitadelChallenge.parse(str(one)) == one


def test_ChallengeReadsEveryMember() -> None:
    made = ZitadelChallenge(
        error="insufficient_user_authentication",
        error_description='say "hi"',
        scope=("a", "b"),
        acr_values=("mfa",),
        max_age_seconds=300,
        resource_metadata="https://x/.well-known/oauth-protected-resource",
        algs=("ES256",),
    )
    assert ZitadelChallenge.parse(["Basic x", str(made)]) == made


def test_ADPoPChallengeNamesTheAlgorithms() -> None:
    assert str(ZitadelChallenge(scheme="DPoP", algs=("ES256",))) == 'DPoP algs="ES256"'


def test_ADPoPChallengeWritesTheMetadataBeforeTheAlgorithms() -> None:
    challenge = ZitadelChallenge(
        scheme="DPoP", resource_metadata="https://a.example/m", algs=("ES256", "EdDSA")
    )
    header = str(challenge)
    assert header == 'DPoP resource_metadata="https://a.example/m", algs="ES256 EdDSA"'
    found = ZitadelChallenge.parse([header])
    assert found is not None and found.algs == ("ES256", "EdDSA")


def test_ChallengeCannotInjectHeaderLines() -> None:
    text = str(ZitadelChallenge(error_description="a\r\nSet-Cookie: x"))
    assert "\r" not in text and "\n" not in text


def test_ChallengeCannotInjectHeaderLinesThroughTheRealm() -> None:
    text = str(ZitadelChallenge(realm="a\r\nX: y"))
    assert "\r" not in text and "\n" not in text


def test_ProblemWrite() -> None:
    problem = ZitadelProblem(title="No", status=403, type="", extensions={"status": 1, "x": 2})
    response = problem.to_response([("x-a", "b")])
    assert json.loads(response.body) == {"title": "No", "status": 403, "x": 2}
    assert response.headers.get("content-type") == "application/problem+json"
    with pytest.raises(ZitadelAuthError):
        ZitadelProblem(title="No", status=200)


@pytest.mark.parametrize("status", [600, 400.5])
def test_ProblemRefusesAStatusOutsideErrors(status: float) -> None:
    with pytest.raises(ZitadelAuthError) as refused:
        ZitadelProblem(title="No", status=status)
    assert str(refused.value) == "config_invalid (status)"


_DASHES = "-" * 200_000
_OPEN_QUOTES = 'a="\\' * 50_000


@pytest.mark.parametrize(
    "header", [f"Bearer {_DASHES}", f"Bearer {_OPEN_QUOTES}"], ids=["dashes", "quotes"]
)
def test_ParseChallengeIsQuick(header: str) -> None:
    started = time.perf_counter()
    found = ZitadelChallenge.parse(header)
    elapsed = time.perf_counter() - started
    assert found is not None and found.error is None
    assert elapsed < 1
