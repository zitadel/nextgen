"""Sends requests with a token, and only to the origins that may see it."""

from __future__ import annotations

import re
from collections.abc import Sequence
from dataclasses import replace

from zitadel_auth.failure.failure import config_invalid
from zitadel_auth.internal.text import is_secure_url, origin
from zitadel_auth.port.transport import Request, Response, Transport, fetch, urllib_transport
from zitadel_auth.proof.signature import ZitadelProofSender
from zitadel_auth.token.token import ZitadelTokenSource

_NONCE = re.compile(r'(?:^|[ ,])error=(?:"use_dpop_nonce"|use_dpop_nonce(?![\w-]))')


class ZitadelAuthorizedClient:
    """Adds the token to requests of the allowed origins. Without a list, the first origin."""

    def __init__(
        self,
        source: ZitadelTokenSource,
        *,
        proof: ZitadelProofSender | None = None,
        origins: Sequence[str] = (),
        transport: Transport = urllib_transport,
        timeout: float = 10.0,
    ) -> None:
        self._source = source
        self._proof = proof
        self._allowed = {origin(one) for one in origins}
        self._transport = transport
        self._timeout = timeout
        # The last DPoP-Nonce of each origin.
        self._nonces: dict[str, str] = {}

    def send(self, request: Request) -> Response:
        target = origin(request.url)
        if not self._allowed:
            self._allowed.add(target)
        if target not in self._allowed:
            return self._transport(request, self._timeout)
        if not is_secure_url(request.url):
            raise config_invalid("resource")
        token = self._source.token()
        proof = self._proof or self._source.proof
        # Only a sender of DPoP proofs takes the nonce of a server.
        if proof is not None and hasattr(proof, "thumbprint"):

            def attempt() -> Response:
                out = proof.prove(request, token, self._nonces.get(target))
                # A redirect could take the token to another origin.
                answer = fetch(self._transport, out, self._timeout)
                nonce = answer.headers.get("dpop-nonce")
                if nonce:
                    self._nonces[target] = nonce
                return answer

            answer = attempt()
            asked = (
                answer.status == 401
                and "dpop-nonce" in answer.headers
                and _NONCE.search(answer.headers.get("www-authenticate") or "")
            )
            return attempt() if asked else answer
        if proof is None:
            out = replace(request, headers=request.headers.copy())
            out.headers.set("authorization", f"Bearer {token.reveal()}")
        else:
            out = proof.prove(request, token, None)
        return fetch(self._transport, out, self._timeout)
