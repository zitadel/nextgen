from concurrent.futures import ThreadPoolExecutor
from dataclasses import replace
from typing import Any
from urllib.parse import urlencode, urlsplit

import pytest
from helpers import Clock, code_of, get, json_response, query

import zitadel_auth.logout as logout_package
from zitadel_auth.auth import ZitadelAuth
from zitadel_auth.config.config import ZitadelAuthConfig, ZitadelLifetime
from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import (
    ZitadelAccessToken,
    ZitadelIdToken,
    ZitadelRefreshToken,
    ZitadelSecret,
)
from zitadel_auth.grant.grant import ZitadelTokenSet
from zitadel_auth.internal.text import b64url, to_json
from zitadel_auth.jose.jose import ZitadelJwt
from zitadel_auth.logout.logout import ZitadelLogoutStartOptions
from zitadel_auth.options import ZitadelAuthOptions
from zitadel_auth.port.port import ZitadelMemoryCache
from zitadel_auth.port.transport import Headers, Request, Response
from zitadel_auth.session.session import ZitadelUserSession
from zitadel_auth.session.sources import ZitadelMemoryStore, ZitadelStoredSession
from zitadel_auth.testkit.fakes import TEST_SECRET
from zitadel_auth.testkit.issuer import ZitadelFakeIssuer

_FILE = {
    "cases": [
        {
            "name": "by session",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImEiLCJzaWQiOiJzMSJ9.RTHbjq1B0HPReio4ytoRDGGOvxSskpwvefxOPUe44wf93agdRN5BbglCvmjAtpdb8QsCKPUQNskZCnu2ItbscFOVdCH02umnfm9ZoAEbllIudvu2X8lGuFVkBSwVz79U4v7vR5tkU8nVNLzJ1IV-AKivUXpciQSyqC18ZLMRjxdCWK10eZDYWRdGlZuAuuaGnUu1-1PGsgr2IsgvSTuDHeKXAxtl03UN1-OlKopm44x9KeWftFrElHU7sm89AgvWCNSJVtKxC6dXfy_VMXht2otIprCMS6QfcBaWrqT6rD61LxpFppBSvg73yo4H-vo0kQtbN8rCjPWHG_g6a9Fcdw",
            "accepted": True,
        },
        {
            "name": "by user, type JWT",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImIiLCJzdWIiOiJhZGEifQ.V4JmqHmeQjh6W7QMCZinsSqsZYUyc9JV2-zXTMg3_L7hXZ2aUQBFTuDVGpg3LrcymHTe1Gy7sZIU5DShNZe-fgoe18WPzuN0Yv500b9hqRUF2zfEfJaSukYi_N_7lmM8y-vO0mMP_zEgi0NKJTYAkRoHSJyBR_85GB3fD9QR49p5DE7ZBJivgC-4zDosYumeQs87lkDxr0a--50j2q84pegTNGua2NAhykXBxJo30bcukso9GBOfKyVw9_vFGiuwuIvdUebre6dp4RWzYHO8jkRtOkJECiRJVnkUbYOcQSf9FAgzG3z_43DAurEqn5sSYDtsVf663Z2IkDQS8wRC3A",
            "accepted": True,
        },
        {
            "name": "no event",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiYyIsInNpZCI6InMxIn0.aIxmOMgTq5K0VCozfLBe-OkgkNPXrkPASl0nY9vlZ9gu5-Zx9cOVYuOfQeoCR7ylpkX2SE0EV4yTO-ZmPzwqSscnbuK0iVCoOTcAkyOBnTP5cinIBm8UXYVerOOEoeSXliiLMsV6EYZ5wVUynS1Ok2Z-dNGRSiAeIbATQDmiUTUkvxbbGP3hwxCGMTXCGsnlblRGiwNT1aQp1mC55XVKY9-2eR3_t-Fkk16MFepx2S5MdbU2g7epY68irV91wyUvGBY3erwkI2TpzYWzU4l989CUoryAwxnoDPiVQSZ4-u5sBurwRHYvJr3obNuXsyoeSHl5vtaUpF7gaBA5rHWrhQ",
            "accepted": False,
        },
        {
            "name": "with nonce",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImQiLCJub25jZSI6Im4iLCJzaWQiOiJzMSJ9.HyEJX9SCDq4yhPtsTIVOqoEWw-wa4EhU0EsKnYJCSuPupMqiUDNR0jXZyycG_c0rTt3apBI7LZ5K1obr9MxomWuITgn8rklsllWLmN5aIdIkMZjITmRi_5ExIRcEe4JqpyrXQUdGQMj5sipcPEBberqpm1wGnuZe54HR5K6yvxXxak4WUdBVHIRrWQt7QginuzvXzB_TMqq7S6Ftt6zIH8z9vCsYc1o9qSfu4EKPegeg9_23Hy2KO8SSMFysFKE_eNs-NKyptz57IsMeDHKf738DtaCIq6s_R8BaTB-aaDkxYev03ysOAHwta_EaJEMTXIMpHfKY6bebAOpXb013HQ",
            "accepted": False,
        },
        {
            "name": "wrong audience",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJvdGhlciIsImV2ZW50cyI6eyJodHRwOi8vc2NoZW1hcy5vcGVuaWQubmV0L2V2ZW50L2JhY2tjaGFubmVsLWxvZ291dCI6e319LCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiZSIsInNpZCI6InMxIn0.I-Ghm7aR4kWidOUlIvJwydrViKGSpriCJfCiGZ1mVZo5nIdRUJ1rZg-u5BHcXhJH_Eya2NpYotKGyQHYB6Hztz7CYPH1eMMZUCWD3xzPLmzrcn3yLDV8wCVMdLb9QyTpuIn02YBqWUQjqdnCbAsIgjtgbWttFD77YFqiXJKTHXv2Ah2qO5bfIwsc-AoeIp9MfSuvWlGAhoys0yLQ47tMQ3wJDUXcHzfqtIldplAGfI3zy3kn7_FdN1oD51VlR5TgEkpiqDm4zry80Y6-WKbnPyYPHbVphfGtfIgBSmKZEjD1dwGTVI9USMtuU38eWlyngPC1kxj2103C0E4QwfLVXQ",
            "accepted": False,
        },
        {
            "name": "wrong issuer",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImYiLCJzaWQiOiJzMSJ9.clydkLoJWL-_DEXBQZ_24AJS-KZFpi343EwmPogEQDXlBHtQdboGKQJ6slCu5xJq2WYU8_Q_X6E2eD4c92wkCezB6u85jCcYwSSwuic-ZYMF2YOmg_xAoK9kc0-YYNr6DuqYSi-MIBLnTBfWEAB458MsM1kjV3qWFJj31l4ZW8sw816-xUes_f_vO8ypOpCM-5MnKUe4GQEn_7MisN_cDk8w1gxSGLm3BLbxvksnDxOZFmGQ5sCoRTGlc3LY7J30Y7zx-n-t51nCgV-EtM6wIwJhVB8_lNa8sbSPONLt7qWgA8dtxYR1qefSmM0tziMMnDcnjS5iBdYxmCngbcT9vw",
            "accepted": False,
        },
        {
            "name": "expired",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTYzMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImciLCJzaWQiOiJzMSJ9.L0C6TWhY5iGs2K8Catd3B6g6KBo5JIkbSeVLVJdDGZOGcqWOtpUFCKQ-bNMrSwoy_UijwLp0RxK8I1tiwul6daiRoDeEj8FPY016QUb3EOCy-7uonz4asq_JXLSsn5Q4Sabn05jrqmuayoI4cYYcwaweoCMrqz1bIQGr8MV8tJWBQ22M2oDGf1hglNmvOZj5IJroTmvDYwuvIwrSWsMq7GgNHppjeYrbTv7snAugq39f6eYOZG5nFRyyU5oEaGlZyACU4UVX-ryfZU1bdprbsMFOuboJ3y1V-5B3aIBnBC6lJArpnXa01EjeF94jDiFkCiZcLxsXgBuvOOsfWKAHJg",
            "accepted": False,
        },
        {
            "name": "no token ID",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsInNpZCI6InMxIn0.Ze1XbfiZEBccodCc7BeGomAng0o4flLv-A9BhkSqxUFzgn6YTJfpC97wPydz9B95Nn4LUOGT0ZRyxQpRTpzEhrhF5DC-QzFsllTCCbNXd1BtZiVNXnmg6ksySF1jBWj22oFoFd01fOMGl6wRXC_wKhhFpES1ZBmrjto2oPc-TwPD6AoW0IG5mMYcErxGIo6VKYwU-sJfCgqI5tktR4Na3IoB0lqBn9zP42sxKDhUvQ85m0e6Wctpy3Sv5JGUYKDLfWqjEMsXMU5ObNHBGOwtc2Vb5gDQzyYicV-O8Z5CKgv-gmR4xYG1Og9ib1mBj4nqqUTT0XYspQu4CgXNtFRfpQ",
            "accepted": False,
        },
        {
            "name": "no user and no session",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImgifQ.gvgS2FPIsW9-UywMx-E3ZaqE2ICGANOhMhHOh5BKPHNIdiqF7H1bwAl77od44LI8M-_dkBevWdRL5KKLBTKroVT6ciWnphdDNbdDJYNdFiQse02_O9J3BZ6Mq4sBWuvYpcinaeO8YPLB4dcWoF78lkpNdJCiKScV2sLxVFr9sEECij2lJqCgkfxdLAWvvXz_CcdWN1C1OschaBLYWHqNao-UXZeP1q38MXbz5jQlQ8Bck06Ea68lR04NrzLX5XxO16hRjVYV3av17SnUbh5wODcJ2Hq65dXOiZV-jkKApybjlJZTZZOBjKrAqmKpsum_pKjD2aFye96tgmwkMg0v3A",
            "accepted": False,
        },
        {
            "name": "access token type",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImkiLCJzaWQiOiJzMSJ9.iCnt7jkTrk0Sgviat4SxU4Ewe2i7HxgjS5V53sYVcEwFMiUMbrOVLXeGdXwg-MSq9fCFQ8Qku08QydWeytMLWXSJyroKcJkl9ddMxkI7JrTY5AY16HFAEUwMSxShTkUsYE8IeYfpPCkiibE8MVEu-W5ufjoXIIFqWh1y2R8PAy0D1FZ5c15kYngK5LLNQZIjfH_i5Cw-z76UJ0e4W3wiVX5z0FflnzZshSy03DUyPqzDMEbB2ljJVwe56GC59ZvR9BaQBxb6vRdYTBEnBLZ_a-Qrh1NClfQk8MnC8BjlFHaIk0_iNkQGJzKtj6X70KHPwPoSDT7RAAWQKjERw_QFfg",
            "accepted": False,
        },
        {
            "name": "wrong key",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImsiLCJzaWQiOiJzMSJ9.ClqV9bu5QwXiqGAWSrLWo9QEnyxF1ra8ZjF2ypd8Hdk2p4l58yjs95ZcFzxivwreQpcG8d3IlZyXlDDB1VMAwfRmM1Ykzg0iTnigtUbkEr_e5Za9uLUyjuVu6kHC3bTQD8pXUs4pFa9jlwLZEHUYaV52R-Z1Rvg0C-9qye-0yJdNSbbgRr5GqrwQ4mmaTRy8WBTRaCAj46k-UnIXnkTXJpedDm07zsVoFplBdt_9yV4krp3mGC3EilhsKc8APpvQUAdVzPlpgQ_K-RVkScU6j8Ju1GOofwEQY-dACr2WC8fzryGYRz-uyKbXQiLyElcz4Ks2evUfiq7JbuRxkbKqJQ",
            "accepted": False,
        },
    ],
    "clientId": "app",
    "issuer": "https://zitadel.example.com",
    "jwks": {
        "keys": [
            {
                "use": "sig",
                "kty": "RSA",
                "kid": "rsa-1",
                "alg": "RS256",
                "n": "nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q",
                "e": "AQAB",
            }
        ]
    },
    "now": 1800000000,
}


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_name(case: dict) -> None:
    clock = Clock(_FILE["now"])
    issuer = _FILE["issuer"]
    metadata = {
        "issuer": issuer,
        "authorization_endpoint": f"{issuer}/authorize",
        "token_endpoint": f"{issuer}/token",
        "jwks_uri": f"{issuer}/keys",
    }

    def transport(request: Request, timeout: float) -> Response:
        return json_response(_FILE["jwks"] if request.url.endswith("/keys") else metadata)

    secret = ZitadelSecret("s" * 32)
    lifetime = ZitadelLifetime(3600, 3600)
    auth = ZitadelAuth(
        ZitadelAuthConfig(
            issuer=issuer,
            client_id=_FILE["clientId"],
            redirect_url="https://app.example.com/auth/callback",
            secrets=(secret,),
            lifetime=lifetime,
        ),
        ZitadelAuthOptions(
            clock=clock,
            transport=transport,
            session_source=ZitadelStoredSession(
                store=ZitadelMemoryStore(),
                sealer=ZitadelSealer([secret]),
                lifetime=lifetime,
                clock=clock,
            ),
        ),
    )
    response = auth.logout.back_channel().receive(
        Request(
            "https://app.example.com/auth/backchannel-logout",
            "POST",
            Headers({"content-type": "application/x-www-form-urlencoded"}),
            urlencode({"logout_token": case["token"]}).encode(),
        )
    )
    assert (response.status == 200) == case["accepted"]


def _app(
    stored: bool = True,
    store: ZitadelMemoryStore | None = None,
    issuer: ZitadelFakeIssuer | None = None,
    cache: ZitadelMemoryCache | None = None,
) -> tuple[Any, ...]:
    issuer = issuer or ZitadelFakeIssuer()
    store = store or ZitadelMemoryStore()
    source = ZitadelStoredSession(
        sealer=ZitadelSealer([ZitadelSecret(TEST_SECRET)]),
        lifetime=ZitadelLifetime(3600, 86_400),
        store=store,
        clock=issuer.clock,
    )
    options = ZitadelAuthOptions(
        transport=issuer,
        clock=issuer.clock,
        session_source=source if stored else None,
        cache=cache,
    )
    return issuer, ZitadelAuth(issuer.config(), options), store, source


def _log_in(issuer: ZitadelFakeIssuer, source: ZitadelStoredSession) -> list[str]:
    now = issuer.clock.now()
    session = ZitadelUserSession(
        clock=issuer.clock,
        id="session-ada",
        user_id="ada",
        server_session_id="sid-ada",
        created_at=now,
        last_used=now,
        tokens=ZitadelTokenSet(
            access_token=ZitadelAccessToken("access"),
            refresh_token=ZitadelRefreshToken("refresh"),
            id_token=ZitadelIdToken("id"),
            expires_at=now + 600,
        ),
    )
    return list(source.save(session))


def test_ends_the_session_and_sends_the_user_to_the_server() -> None:
    issuer, auth, store, source = _app()
    cookies = _log_in(issuer, source)
    redirect = auth.logout.start(
        get("/", cookies), ZitadelLogoutStartOptions(return_to="/goodbye", revoke_tokens=True)
    )
    sent = query(redirect.location)
    assert urlsplit(redirect.location).path == "/logout"
    assert sent["id_token_hint"] == "id" and sent["state"]
    assert store.read("session-ada") is None and "refresh" in issuer.revoked
    back = auth.logout.finish(get(f"/auth/logout/callback?state={sent['state']}", redirect.cookies))
    assert back.location == "/goodbye"
    wrong = get("/auth/logout/callback?state=x", redirect.cookies)
    assert code_of(lambda: auth.logout.finish(wrong)) == "callback_invalid"


def test_keeps_the_internal_parts_out_of_the_public_module() -> None:
    assert not hasattr(logout_package, "ZitadelBackChannelReceiver")


def test_keeps_a_dot_in_the_return_address() -> None:
    issuer, auth, _, source = _app()
    cookies = _log_in(issuer, source)
    redirect = auth.logout.start(
        get("/", cookies), ZitadelLogoutStartOptions(return_to="/bye.html")
    )
    state = query(redirect.location)["state"]
    back = auth.logout.finish(get(f"/auth/logout/callback?state={state}", redirect.cookies))
    assert back.location == "/bye.html"


@pytest.mark.parametrize(
    "change",
    [lambda state: state[1:], lambda state: f"{state}x", lambda state: state.upper()],
    ids=["shorter", "longer", "in_another_case"],
)
def test_refuses_a_state_that_is(change: Any) -> None:
    issuer, auth, _, source = _app()
    cookies = _log_in(issuer, source)
    redirect = auth.logout.start(get("/", cookies), ZitadelLogoutStartOptions(return_to="/bye"))
    state = query(redirect.location)["state"]
    back = get(f"/auth/logout/callback?state={change(state)}", redirect.cookies)
    assert code_of(lambda: auth.logout.finish(back)) == "callback_invalid"


def test_is_refused_when_the_application_did_not_seal_it() -> None:
    _, auth, _, _ = _app()
    back = get("/auth/logout/callback?state=x", ["__Host-zitadel-logout=x./bye"])
    assert code_of(lambda: auth.logout.finish(back)) == "callback_invalid"


def test_ends_the_local_session_also_when_a_token_cannot_be_cancelled() -> None:
    issuer, auth, store, source = _app()
    cookies = _log_in(issuer, source)
    issuer.answers["/revoke"] = lambda: Response(500, Headers(), b"")
    auth.logout.start(get("/", cookies), ZitadelLogoutStartOptions(revoke_tokens=True))
    assert store.read("session-ada") is None


def test_cancels_the_tokens_of_each_resource_and_skips_one_without_a_token() -> None:
    issuer, auth, _, source = _app()
    cookies = _log_in(issuer, source)
    session = source.load(get("/", cookies))
    assert session is not None
    orders = ZitadelTokenSet(
        access_token=ZitadelAccessToken("orders-token"), expires_at=issuer.clock.now() + 600
    )
    source.save(session.replace(resource_tokens={"https://orders.example.com": orders}))
    auth.logout.start(get("/", cookies), ZitadelLogoutStartOptions(revoke_tokens=True))
    assert "orders-token" in issuer.revoked


def test_RevocationSkipsAResourceWithoutAToken() -> None:
    issuer, auth, _, source = _app()
    cookies = _log_in(issuer, source)
    session = source.load(get("/", cookies))
    assert session is not None
    source.save(session.replace(requested_resources={"https://payroll.example.com": None}))
    stored = source.load(get("/", cookies))
    assert stored is not None and len(stored.requested_resources) == 1
    auth.logout.start(get("/", cookies), ZitadelLogoutStartOptions(revoke_tokens=True))
    assert set(issuer.revoked) <= {"refresh", "access"} and "refresh" in issuer.revoked


def test_does_not_return_to_a_foreign_address() -> None:
    auth = _app()[1]
    options = ZitadelLogoutStartOptions(return_to="https://evil.example.com")
    assert auth.logout.start(get("/"), options).location == "/"


@pytest.mark.parametrize(
    ("value", "want"),
    [
        ("/orders?page=2", "/orders?page=2"),
        ("/", "/"),
        ("//evil.example.com", "/"),
        ("/\\evil.example.com", "/"),
        ("/%2F%2Fevil.example.com", "/"),
        ("/%5Cevil.example.com", "/"),
        ("https://evil.example.com/a", "/"),
        ("javascript:alert(1)", "/"),
        ("orders", "/"),
    ],
)
def test_returns_from_to(value: str, want: str) -> None:
    options = ZitadelLogoutStartOptions(return_to=value)
    assert _app()[1].logout.start(get("/"), options).location == want


def _message(token: str) -> Request:
    headers = Headers({"content-type": "application/x-www-form-urlencoded"})
    body = urlencode({"logout_token": token}).encode()
    return Request("https://app.example.com/auth/backchannel-logout", "POST", headers, body)


class _Failing(ZitadelMemoryStore):
    """A store whose first deletion fails."""

    failed = False

    def delete_by_server_session(self, server_session_id: str) -> None:
        if not self.failed:
            self.failed = True
            raise OSError("the store is down")
        super().delete_by_server_session(server_session_id)


def test_BackChannel() -> None:
    issuer, auth, store, source = _app()
    receiver = auth.logout.back_channel()
    _log_in(issuer, source)
    token = issuer.logout_token(session_id="sid-ada")
    access = issuer.token({"aud": ["https://api"]})
    for one, want in ((access, 400), ("nonsense", 400), (token, 200), (token, 400)):
        assert receiver.receive(_message(one)).status == want
    assert store.read("session-ada") is None
    assert receiver.receive(get("/")).status == 405
    # A message can come again after a failure of the store.
    issuer, auth, store, source = _app(store=_Failing())
    receiver = auth.logout.back_channel()
    _log_in(issuer, source)
    message = issuer.logout_token(session_id="sid-ada")
    assert receiver.receive(_message(message)).status == 503
    issuer.clock.advance(2)
    for want in (200, 400):
        assert receiver.receive(_message(message)).status == want
    assert store.read("session-ada") is None
    _the_type_is_optional_and_the_event_is_an_object()


def _the_type_is_optional_and_the_event_is_an_object() -> None:
    issuer, auth, _, _ = _app()
    receiver = auth.logout.back_channel()
    claims = ZitadelJwt.peek(issuer.logout_token(session_id="sid-ada"))
    issuer.claims = {}
    event = "http://schemas.openid.net/event/backchannel-logout"
    cases: list[tuple[str | None, Any, int]] = [
        (None, {}, 400),
        ("", {}, 400),
        ("application/", {}, 400),
        ("Logout+JWT", {}, 200),
        ("at+jwt", {}, 400),
        ("logout+jwt", True, 400),
    ]
    for index, (typ, value, status) in enumerate(cases):
        body = {**claims, "jti": f"j{index}", "events": {event: value}}
        token = issuer.token(body, {"typ": typ})
        assert receiver.receive(_message(token)).status == status, typ
    now = int(issuer.clock.now())
    body = {
        **claims,
        "iat": now,
        "exp": now + 120,
        "jti": "untyped",
        "events": {event: {}},
    }
    header = {"alg": issuer._signer.public_key().algorithm}
    data = f"{b64url(to_json(header))}.{b64url(to_json(body))}"
    token = f"{data}.{b64url(issuer._signer.sign(data.encode()))}"
    assert receiver.receive(_message(token)).status == 200


def _logout_under(issuer: ZitadelFakeIssuer, jti: str) -> str:
    claims = {
        "jti": jti,
        "sid": "sid-ada",
        "events": {"http://schemas.openid.net/event/backchannel-logout": {}},
    }
    return issuer.token(claims, {"typ": "logout+jwt"})


def test_keeps_the_same_message_id_of_two_issuers_apart() -> None:
    first = ZitadelFakeIssuer()
    other = ZitadelFakeIssuer("https://other.example.com", clock=first.clock)
    cache = ZitadelMemoryCache(clock=first.clock)
    issuer, auth, _, _ = _app(issuer=first, cache=cache)
    other_issuer, other_auth, _, _ = _app(issuer=other, cache=cache)
    receiver = auth.logout.back_channel()
    other_receiver = other_auth.logout.back_channel()
    assert receiver.receive(_message(_logout_under(issuer, "shared"))).status == 200
    assert other_receiver.receive(_message(_logout_under(other_issuer, "shared"))).status == 200
    assert receiver.receive(_message(_logout_under(issuer, "shared"))).status == 400


@pytest.mark.parametrize("typ", ["JWT", "logout+jwt"])
def test_ends_the_sessions_for_a_token_of_type(typ: str) -> None:
    issuer, auth, store, source = _app()
    _log_in(issuer, source)
    claims = ZitadelJwt.peek(issuer.logout_token(session_id="sid-ada"))
    issuer.claims = {}
    token = issuer.token({**claims, "jti": "typed"}, {"typ": typ})
    assert auth.logout.back_channel().receive(_message(token)).status == 200
    assert store.read("session-ada") is None


@pytest.mark.parametrize(
    ("typ", "jti", "status"),
    [
        ("application/logout+jwt", "prefixed", 200),
        ("", "empty_type", 400),
        ("Logout+JWT", "upper_case_type", 200),
        ("at+jwt", "another_type", 400),
        (5, "numeric_type", 400),
        (None, "null_type", 400),
    ],
)
def test_answers_a_token_with(typ: Any, jti: str, status: int) -> None:
    issuer, auth, _, source = _app()
    receiver = auth.logout.back_channel()
    _log_in(issuer, source)
    claims = ZitadelJwt.peek(issuer.logout_token(session_id="sid-ada"))
    issuer.claims = {}
    token = issuer.token({**claims, "jti": jti}, {"typ": typ})
    assert receiver.receive(_message(token)).status == status


@pytest.mark.parametrize("value", [[], "yes"], ids=["a_list", "a_string"])
def test_BackChannelRefusesAnEventThatIsNotAnObject(value: Any) -> None:
    issuer, auth, store, source = _app()
    _log_in(issuer, source)
    claims = ZitadelJwt.peek(issuer.logout_token(session_id="sid-ada"))
    issuer.claims = {}
    event = "http://schemas.openid.net/event/backchannel-logout"
    token = issuer.token(
        {**claims, "jti": "event", "events": {event: value}}, {"typ": "logout+jwt"}
    )
    assert auth.logout.back_channel().receive(_message(token)).status == 400
    assert store.read("session-ada") is not None


def test_accepts_only_one_of_two_equal_messages_at_the_same_moment() -> None:
    issuer, auth, store, source = _app()
    receiver = auth.logout.back_channel()
    _log_in(issuer, source)
    message = _message(issuer.logout_token(session_id="sid-ada"))
    with ThreadPoolExecutor(max_workers=2) as pool:
        statuses = list(pool.map(lambda _: receiver.receive(message).status, range(2)))
    assert sorted(statuses) == [200, 400]


def test_marks_a_logout_message_under_the_shared_replay_key() -> None:
    issuer = ZitadelFakeIssuer()
    cache = ZitadelMemoryCache(clock=issuer.clock)
    _, first, _, _ = _app(issuer=issuer, cache=cache)
    _, second, _, _ = _app(issuer=issuer, cache=cache)
    message = _message(_logout_under(issuer, "marked"))
    assert first.logout.back_channel().receive(message).status == 200
    assert second.logout.back_channel().receive(message).status == 400


def test_refuses_a_body_of_more_than_1_mib() -> None:
    issuer, auth, store, source = _app()
    _log_in(issuer, source)
    headers = Headers({"content-type": "application/x-www-form-urlencoded"})
    body = b"a" * (1024 * 1024 + 1)
    request = Request("https://app.example.com/auth/backchannel-logout", "POST", headers, body)
    assert auth.logout.back_channel().receive(request).status == 400
    assert store.read("session-ada") is not None


def test_has_no_back_channel_with_the_cookie_session() -> None:
    assert code_of(_app(stored=False)[1].logout.back_channel) == "config_invalid"


def test_goes_to_the_return_page() -> None:
    def down(request: Request, timeout: float) -> Response:
        raise OSError("down")

    env = {
        "ZITADEL_URL": "https://id.example.com",
        "ZITADEL_PROJECT_ID": "abc",
        "ZITADEL_PROJECT_SECRET": "s",
    }
    config = replace(ZitadelAuthConfig.from_env(env), default_return_to="/bye")
    auth = ZitadelAuth(config, ZitadelAuthOptions(transport=down))
    headers = Headers({"cookie": "__Host-zitadel_session_abc=tok"})
    redirect = auth.logout.start(Request("https://app.example.com/auth/logout", "POST", headers))
    assert redirect.location == "/bye" and len(redirect.cookies) == 1
    assert "Max-Age=0" in redirect.cookies[0]


def test_sends_the_id_token_and_cancels_the_refresh_token() -> None:
    issuer, auth, _, source = _app()
    cookies = _log_in(issuer, source)
    redirect = auth.logout.start(get("/", cookies), ZitadelLogoutStartOptions(revoke_tokens=True))
    assert query(redirect.location)["id_token_hint"] == "id"
    assert "refresh" in issuer.revoked


def test_goes_to_the_return_page_without_a_session() -> None:
    auth = _app()[1]
    redirect = auth.logout.start(get("/"), ZitadelLogoutStartOptions(return_to="/bye"))
    assert redirect.location == "/bye" and redirect.cookies == ()


def test_refuses_a_return_with_a_wrong_state() -> None:
    auth = _app()[1]
    back = get("/auth/logout/callback?state=x")
    assert code_of(lambda: auth.logout.finish(back)) == "callback_invalid"


def test_clears_the_cookie_also_when_the_metadata_cannot_be_read() -> None:
    issuer, auth, _, source = _app()
    cookies = _log_in(issuer, source)
    issuer.answers["/.well-known/openid-configuration"] = lambda: Response(500, Headers(), b"")
    redirect = auth.logout.start(get("/", cookies), ZitadelLogoutStartOptions(return_to="/bye"))
    assert redirect.location == "/bye"
    assert "Max-Age=0" in redirect.cookies[0]


@pytest.mark.parametrize(
    "change",
    [
        {"nonce": "n"},
        {"events": {}},
        {"events": {"http://schemas.openid.net/event/backchannel-logout": "yes"}},
        {"events": {"http://schemas.openid.net/event/backchannel-logout": []}},
        {"jti": None},
        {"sid": None, "sub": None},
        {"aud": "x"},
    ],
    ids=[
        "a nonce",
        "no event",
        "an event that is no object",
        "an event that is a list",
        "no jti",
        "no subject or session",
        "another audience",
    ],
)
def test_refuses_a_token_with(change: dict[str, Any]) -> None:
    issuer, auth, store, source = _app()
    _log_in(issuer, source)
    claims = ZitadelJwt.peek(issuer.logout_token(session_id="sid-ada"))
    issuer.claims = {}
    token = issuer.token({**claims, "jti": "refused", **change}, {"typ": "logout+jwt"})
    assert auth.logout.back_channel().receive(_message(token)).status == 400
    assert store.read("session-ada") is not None


def test_accepts_the_same_message_again_after_a_failed_delete() -> None:
    issuer, auth, store, source = _app(store=_Failing())
    receiver = auth.logout.back_channel()
    _log_in(issuer, source)
    message = _message(issuer.logout_token(session_id="sid-ada"))
    assert receiver.receive(message).status == 503
    issuer.clock.advance(2)
    assert receiver.receive(message).status == 200
    assert store.read("session-ada") is None


def test_refuses_a_repeated_message_and_another_method() -> None:
    issuer, auth, _, source = _app()
    receiver = auth.logout.back_channel()
    _log_in(issuer, source)
    message = _message(issuer.logout_token(session_id="sid-ada"))
    assert receiver.receive(message).status == 200
    assert receiver.receive(message).status == 400
    assert receiver.receive(get("/")).status == 405


def test_refuses_text_that_is_no_token() -> None:
    auth = _app()[1]
    assert auth.logout.back_channel().receive(_message("nonsense")).status == 400
