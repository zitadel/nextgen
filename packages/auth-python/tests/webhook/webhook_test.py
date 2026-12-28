import pytest
import vectors

from zitadel_auth.credential.token import ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.port import create_services
from zitadel_auth.port.web import Headers, Request
from zitadel_auth.webhook.webhook import ZitadelWebhookOptions, ZitadelWebhookVerifier

_FILE = vectors.load("webhook")


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_WebhookVectors(case: dict) -> None:
    verifier = ZitadelWebhookVerifier(
        ZitadelSecret(_FILE["secret"]),
        create_services(clock=vectors.Clock(_FILE["now"])),
        ZitadelWebhookOptions(tolerance_seconds=_FILE["toleranceSeconds"]),
    )
    request = Request(
        "https://app.example.com/hook",
        "POST",
        Headers({"zitadel-signature": case["header"]}),
        case["body"].encode(),
    )
    try:
        verifier.verify(request)
        passed = True
    except ZitadelAuthError:
        passed = False
    assert passed == case["valid"]
