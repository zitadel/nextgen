"""What every ``ZitadelRegistration`` must do."""

from __future__ import annotations

from collections.abc import Callable

from zitadel_auth.client.registration import ZitadelRegistration
from zitadel_auth.credential.credential import ZitadelTokenRequest
from zitadel_auth.metadata.metadata import ZitadelServerMetadata
from zitadel_auth.testkit.contracts import ZitadelContractCase, expect_equal


def registration_contract(
    create: Callable[[], ZitadelRegistration], server: ZitadelServerMetadata
) -> list[ZitadelContractCase]:
    def same_client() -> None:
        registration = create()
        first = registration.client(server)
        second = registration.client(server)
        if first is None or not first.client_id:
            raise AssertionError("no client for the server of the contract")
        expect_equal(second and second.client_id, first.client_id, "client ID")

    def signs() -> None:
        found = create().client(server)
        if found is None:
            raise AssertionError("no client for the server of the contract")
        blank = ZitadelTokenRequest(url=server.token_endpoint)
        if found.credential.authenticate(blank) == blank:
            raise AssertionError("the credential did not identify the client")

    return [
        ZitadelContractCase("gives the same client each time", same_client),
        ZitadelContractCase("gives a credential that signs a token request", signs),
    ]
