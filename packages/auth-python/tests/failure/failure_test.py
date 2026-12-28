import json

import pytest
import vectors

from zitadel_auth.failure.failure import (
    ZitadelAuthError,
    ZitadelChallenge,
    ZitadelErrorCode,
    ZitadelProblem,
)

_ERRORS = vectors.load("errors")["codes"]
_CHALLENGE = vectors.load("challenge")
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


def test_ADPoPChallengeNamesTheAlgorithms() -> None:
    assert str(ZitadelChallenge(scheme="DPoP", algs=("ES256",))) == 'DPoP algs="ES256"'


def test_ChallengeCannotInjectHeaderLines() -> None:
    text = str(ZitadelChallenge(error_description="a\r\nSet-Cookie: x"))
    assert "\r" not in text and "\n" not in text


def test_ProblemWrite() -> None:
    problem = ZitadelProblem(title="No", status=403, type="", extensions={"status": 1, "x": 2})
    response = problem.to_response([("x-a", "b")])
    assert json.loads(response.body) == {"title": "No", "status": 403, "x": 2}
    assert response.headers.get("content-type") == "application/problem+json"
    with pytest.raises(ZitadelAuthError):
        ZitadelProblem(title="No", status=200)
