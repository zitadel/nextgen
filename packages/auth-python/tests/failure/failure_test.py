import pytest
import vectors

from zitadel_auth.failure.failure import ZitadelAuthError, ZitadelChallenge, ZitadelErrorCode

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
