import json

from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.authzen.authzen import (
    ZitadelAuthZenConfig,
    ZitadelAuthZenDecider,
    ZitadelEntity,
    ZitadelEvaluation,
)
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.web import Headers, Request, Response
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer


def test_Evaluate() -> None:
    issuer = ZitadelFakeIssuer()
    sent: list[Request] = []

    def transport(request: Request, timeout: float) -> Response:
        if request.url.startswith("https://pdp.example.com"):
            sent.append(request)
            return Response(200, Headers(), json.dumps({"decision": True}).encode())
        return issuer(request, timeout)

    auth = ZitadelAuth(issuer.config(), ZitadelAuthOptions(transport=transport, clock=issuer.clock))

    decider = ZitadelAuthZenDecider(
        auth,
        ZitadelAuthZenConfig(endpoint="https://pdp.example.com/evaluation"),
    )
    question = ZitadelEvaluation(
        ZitadelEntity("identity", "ada"), "read", ZitadelEntity("list", "1")
    )
    assert decider.evaluate([question])[0].allowed
    assert sent[0].headers.get("authorization", "").startswith("Bearer ")
