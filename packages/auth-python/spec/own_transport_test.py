import fixture
import pytest

from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.port.port import urllib_transport
from zitadel_auth.port.transport import Request, Response


def test_EveryCallUsesTheTransportOfTheApplication() -> None:
    calls: list[str] = []

    def counting(request: Request, timeout: float) -> Response:
        calls.append(request.url)
        return urllib_transport(request, timeout)

    fixture.App(transport=counting).auth.ready()
    assert calls


def test_ACallThatTheTransportCannotMakeFails() -> None:
    faults = fixture.Faults()
    faults.down = True
    with pytest.raises(ZitadelAuthError, match="server_unavailable"):
        fixture.App(transport=faults).auth.ready()
