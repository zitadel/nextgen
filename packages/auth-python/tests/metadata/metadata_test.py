import pytest
import vectors

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.metadata.metadata import parse_server_metadata

_FILE = vectors.load("metadata")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_MetadataVectors(case: dict) -> None:
    try:
        parse_server_metadata(case["document"], case["issuer"])
        error = None
    except ZitadelAuthError as refused:
        error = str(refused.code)
    assert error == case["error"]
