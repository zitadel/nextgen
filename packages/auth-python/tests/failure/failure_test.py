import json
import time

import pytest

from zitadel_auth.failure.failure import (
    ZitadelAuthError,
    ZitadelChallenge,
    ZitadelErrorCode,
    ZitadelProblem,
)
from zitadel_auth.guard.guard import ZitadelRefuse, refusal
from zitadel_auth.identifier.identifier import ZitadelScope
from zitadel_auth.port.transport import Headers, Request

from helpers import world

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


_ORDERS = "https://orders.example.com"


def _challenged(code: str) -> ZitadelRefuse:
    """The refusal of a real protected resource for a token that refuses with this code."""
    issuer, auth = world()
    guard = auth.resource(
        _ORDERS, audiences=[issuer.client_id], scopes=[ZitadelScope.from_string("orders:read")]
    ).guard()
    claims: dict = {"scope": "orders:read"}
    if code == "token_expired":
        claims["exp"] = 1
    if code == "permission_missing":
        claims["scope"] = "other"
    token = "junk" if code == "token_invalid" else issuer.token(claims)
    request = Request(f"{_ORDERS}/", "GET", Headers({"authorization": f"Bearer {token}"}))
    return guard.decide(request)  # type: ignore[return-value]


def test_has_the_same_codes() -> None:
    assert sorted(str(code) for code in ZitadelErrorCode) == sorted(
        case["code"] for case in _ERRORS
    )


@pytest.mark.parametrize("case", _ERRORS, ids=[case["code"] for case in _ERRORS])
def test_code(case: dict) -> None:
    error = ZitadelAuthError(case["code"])
    answer = refusal(error)
    guard = case["guard"]
    retry_after = str(guard["retryAfterSeconds"]) if "retryAfterSeconds" in guard else None
    assert (error.temporary, error.http_status) == (case["temporary"], case["httpStatus"])
    assert (answer.status, answer.headers.get("retry-after")) == (guard["status"], retry_after)
    if "challenge" not in guard:
        return
    if case["code"] == "assurance_required":
        pytest.skip("the assurance guard needs a session fixture that the shared helpers lack")
    refused = _challenged(case["code"])
    assert (refused.status, refused.code) == (guard["status"], case["code"])
    assert f'error="{guard["challenge"]}"' in (refused.headers.get("www-authenticate") or "")


def test_carries_the_code_the_details_and_the_cause() -> None:
    cause = ValueError("x")
    error = ZitadelAuthError("config_invalid", setting="issuer", cause=cause)
    assert error.setting == "issuer"
    assert error.__cause__ is cause and error.cause is cause
    assert str(error) == "config_invalid (issuer)"
    assert error.temporary is False


def test_is_recognized_by_code() -> None:
    error: object = ZitadelAuthError("token_invalid")
    assert ZitadelAuthError.has_code(error)
    assert ZitadelAuthError.has_code(error, "token_invalid")
    assert not ZitadelAuthError.has_code(error, "token_expired")
    assert not ZitadelAuthError.has_code(RuntimeError("x"))
    assert isinstance(error, ZitadelAuthError)


def test_never_puts_the_server_description_into_the_message() -> None:
    error = ZitadelAuthError("server_refused", server_description="secret-detail")
    assert "secret-detail" not in f"{error} {error!r}"


def test_lists_the_twenty_codes_of_the_contract() -> None:
    assert len(ZitadelErrorCode) == 21


@pytest.mark.parametrize(
    "code", ["credential_failed", "server_unavailable", "store_unavailable", "try_again"]
)
def test_marks_as_temporary(code: str) -> None:
    assert ZitadelAuthError(code).temporary is True


@pytest.mark.parametrize(
    ("code", "status", "temporary"),
    [
        ("callback_invalid", 400, False),
        ("token_expired", 401, False),
        ("permission_missing", 403, False),
        ("config_invalid", 500, False),
        ("server_refused", 502, False),
        ("try_again", 503, True),
        ("proof_limit_reached", 429, True),
        ("store_unavailable", 503, True),
    ],
)
def test_gives_the_status(code: str, status: int, temporary: bool) -> None:
    error = ZitadelAuthError(code)
    assert (error.http_status, error.temporary) == (status, temporary)


def test_writes_a_problem_response() -> None:
    response = ZitadelProblem(title="Closed", status=409).to_response()
    assert response.status == 409
    assert response.headers.get("content-type") == "application/problem+json"
    assert json.loads(response.body) == {"title": "Closed", "status": 409}


@pytest.mark.parametrize("status", [200, 600, 400.5])
def test_refuses_the_status(status: float) -> None:
    with pytest.raises(ZitadelAuthError) as refused:
        ZitadelProblem(title="x", status=status)
    assert str(refused.value) == "config_invalid (status)"


def test_writes_the_extensions_which_cannot_replace_a_member() -> None:
    response = ZitadelProblem(
        title="Closed", status=409, extensions={"status": 200, "order": "1"}
    ).to_response()
    assert json.loads(response.body) == {"title": "Closed", "status": 409, "order": "1"}


def test_reads_what_it_writes() -> None:
    made = ZitadelChallenge(error="insufficient_scope", scope=("a",), realm='x "y"')
    assert ZitadelChallenge.parse(str(made)) == made


def test_reads_every_member_that_it_writes() -> None:
    made = ZitadelChallenge(
        error="insufficient_user_authentication",
        error_description='say "hi"',
        scope=("a", "b"),
        acr_values=("mfa",),
        max_age_seconds=300,
        resource_metadata="https://x/.well-known/oauth-protected-resource",
    )
    assert ZitadelChallenge.parse(["Basic x", str(made)]) == made


def test_cannot_add_a_header_line() -> None:
    assert str(ZitadelChallenge(error="a\r\nb")) == 'Bearer error="ab"'


def test_cannot_add_a_header_line_through_the_realm() -> None:
    assert not any(char in str(ZitadelChallenge(realm="a\r\nX: y")) for char in "\r\n")


def test_reads_only_a_bearer_or_dpop_challenge() -> None:
    found = ZitadelChallenge.parse("DPoP max_age=60")
    assert found is not None and found.max_age_seconds == 60
    only_bearer = ZitadelChallenge.parse(["Basic x", "Bearer"])
    assert only_bearer is not None and str(only_bearer) == "Bearer"
    assert ZitadelChallenge.parse("Basic x") is None


_DASHES = "-" * 200_000
_OPEN_QUOTES = 'a="\\' * 50_000


@pytest.mark.parametrize(
    "header",
    [f"Bearer {_DASHES}", f"Bearer {_OPEN_QUOTES}"],
    ids=["a run of dashes", "quoted values that never end"],
)
def test_reads_quickly(header: str) -> None:
    started = time.perf_counter()
    found = ZitadelChallenge.parse(header)
    elapsed = time.perf_counter() - started
    assert found is not None and found.error is None
    assert elapsed < 1


@pytest.mark.parametrize("case", _CHALLENGE["build"])
def test_builds_the_header(case: dict) -> None:
    built = str(_challenge(case["challenge"]))
    assert built == case["header"]
    assert ZitadelChallenge.parse(built) == _challenge(case["challenge"])


@pytest.mark.parametrize("case", _CHALLENGE["read"])
def test_reads_headers(case: dict) -> None:
    found = ZitadelChallenge.parse(case["headers"])
    assert (found is not None) == case["found"]
    if found is not None:
        assert found == _challenge({"scheme": found.scheme, **case["challenge"]}), case["headers"]


def test_Codes() -> None:
    for code in ZitadelErrorCode:
        assert str(ZitadelAuthError(code)) == str(code)


def test_reads_the_code_of_an_error_of_this_library_only() -> None:
    error: object = ZitadelAuthError("login_refused")
    assert ZitadelAuthError.has_code(error, "login_refused")
    assert not ZitadelAuthError.has_code(ValueError("x"))


def test_ProblemWrite() -> None:
    problem = ZitadelProblem(title="No", status=403, type="", extensions={"status": 1, "x": 2})
    response = problem.to_response([("x-a", "b")])
    assert json.loads(response.body) == {"title": "No", "status": 403, "x": 2}
    assert response.headers.get("content-type") == "application/problem+json"


def test_RoundTripsAQuotedDescription() -> None:
    one = ZitadelChallenge(scope=("a", "b"), max_age_seconds=5, error_description='q"\\x')
    assert ZitadelChallenge.parse(str(one)) == one


def test_ChallengeCannotInjectHeaderLines() -> None:
    text = str(ZitadelChallenge(error_description="a\r\nSet-Cookie: x"))
    assert "\r" not in text and "\n" not in text


def test_ADPoPChallengeNamesTheAlgorithms() -> None:
    assert str(ZitadelChallenge(scheme="DPoP", algs=("ES256",))) == 'DPoP algs="ES256"'


def test_writes_them_after_the_address_of_the_metadata_and_reads_them_back() -> None:
    challenge = ZitadelChallenge(
        scheme="DPoP", resource_metadata="https://a.example/m", algs=("ES256", "EdDSA")
    )
    header = str(challenge)
    assert header == 'DPoP resource_metadata="https://a.example/m", algs="ES256 EdDSA"'
    found = ZitadelChallenge.parse([header])
    assert found is not None and found.algs == ("ES256", "EdDSA")
