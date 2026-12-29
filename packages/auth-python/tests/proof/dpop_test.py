import hashlib
import os
from collections.abc import Callable
from string import Template

import pytest
from cryptography.hazmat.primitives.asymmetric import ec, ed25519, rsa
from helpers import Clock, pem_of, signed

from zitadel_auth.credential.sealer import ZitadelSealer
from zitadel_auth.credential.token import ZitadelAccessToken, ZitadelSecret
from zitadel_auth.failure.failure import ZitadelAuthError, ZitadelChallenge
from zitadel_auth.internal.text import b64url, to_json
from zitadel_auth.jose.jose import ZitadelJwt, ZitadelPemSigner
from zitadel_auth.port.port import ZitadelAddOutcome, ZitadelMemoryCache, ZitadelQuota
from zitadel_auth.port.transport import Headers, Request
from zitadel_auth.proof import dpop
from zitadel_auth.proof.dpop import ZitadelDPoPChecker, ZitadelDPoPSender
from zitadel_auth.proof.replay import ZitadelReplayGuard
from zitadel_auth.testkit.contracts import proof_checker_contract
from zitadel_auth.testkit.fakes import ZitadelFixedClock
from zitadel_auth.testkit.issuer import fake_signer

_KEY = ed25519.Ed25519PrivateKey.generate()
_X = b64url(_KEY.public_key().public_bytes_raw())
_D = b64url(_KEY.private_bytes_raw())
_CANONICAL = f'{{"crv":"Ed25519","kty":"OKP","x":"{_X}"}}'
_JKT = b64url(hashlib.sha256(_CANONICAL.encode()).digest())


def _proof(header: str, claims: str) -> str:
    written = Template(header).substitute(x=_X, d=_D, k=b64url(os.urandom(6)))
    return f"{b64url(written)}.{claims}"


_FILE = {
    "ath": "SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0",
    "cases": [
        {
            "name": "a valid proof",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "ok",
        },
        {
            "name": "an ES256 proof",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": "m-TMNIgoJKPdmD_emc8_MI0w6-XG02GMSLu193zVNLE",
            "proof": "eyJhbGciOiJFUzI1NiIsImp3ayI6eyJrdHkiOiJFQyIsImNydiI6IlAtMjU2IiwieCI6IkRWMWpNck12T0wySHktQ3lnWWJRMjlXTmFYVDVRSkZZVWVKYTVwZEJiZ0UiLCJ5IjoiWDg1dmZJWVFua2xuWmNTUGE4d0RGMFdaSWJLcW5UQTk2T1RIUm5FNTYySSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.A67jmgURU2Xqgt-14tyGt7OwJmOm5t8iZ2NDmUqj-75cRTavnxnRl8O6luuKWW4eoSHCZrLKUsVSpDRRvTKM1g",
            "result": "ok",
        },
        {
            "name": "iat at the start of the window",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5NzAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "ok",
        },
        {
            "name": "iat at the end of the window",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "ok",
        },
        {
            "name": "iat too old",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5Njk5LCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "iat too far ahead",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAxLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "no iat",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwianRpIjoiaWQtMSJ9",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "iat is text",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoiMTcwMDAwMDAwMCIsImp0aSI6ImlkLTEifQ",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "no jti",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwfQ",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "another method",
            "now": 1700000000,
            "method": "DELETE",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "htm in lower case",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiZ2V0IiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "another path",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/other",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "another host",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9ldmlsLmV4YW1wbGUuY29tL29yZGVycyIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "another scheme",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cDovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "htu with user info",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hQGFwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "htu with query, fragment, default port and capitals",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiSFRUUFM6Ly9BUEkuZXhhbXBsZS5jb206NDQzL29yZGVycz94PTEjeSIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9",
                ),
                _KEY,
            ),
            "result": "ok",
        },
        {
            "name": "the query of the request is ignored",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders?page=2",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "ok",
        },
        {
            "name": "an escaped slash is not a slash",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/a/b",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vYSUyRmIiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "an unreserved character can be escaped",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vJTZGcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ",
                ),
                _KEY,
            ),
            "result": "ok",
        },
        {
            "name": "no ath",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJodG0iOiJHRVQiLCJodHUiOiJodHRwczovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "the ath of another token",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiIyU21LRU5Hd2MxZzMzRXZZWGF4a0d3ODg3eWVrZmwxVHBVOHZQMXN2el9vIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "another token with this proof",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "stolen",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "a key that the token is not bound to",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": "eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6IlBXSkZ6VElBOTBlRlB2WGRXaVZOUlYwMkkwMnU3aUxCcjhiVUNNYUQ3dTgifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.akEBURLfBUKhbgCfGoso_90ee9oV1nrQnQbnVC6VOmnZA91UQozMrOB5BEJys9tZFbngEtWgzVqdUlwSYYGTCw",
            "result": "invalid_token",
        },
        {
            "name": "a token that is bound to no key",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": "",
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_token",
        },
        {
            "name": "signed by another key than the jwk",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                ed25519.Ed25519PrivateKey.generate(),
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "typ JWT",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"JWT"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "no typ",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"}}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "no jwk",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": "eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0In0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.hccYNd4wvs7Tsrkutpjt_QoSY4OkAJE28on3cSzMmf_M1kEoTriG1-jIFsTFLZwJQy6qF30sWA8LXbAGOo_VCw",
            "result": "invalid_dpop_proof",
        },
        {
            "name": "a jwk with the private key",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x","d":"$d"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "a critical header",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","crit":["exp"],"jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "alg none",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": _proof(
                '{"alg":"none","typ":"dpop+jwt","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"}}',
                "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
            )
            + ".",
            "result": "invalid_dpop_proof",
        },
        {
            "name": "alg HS256",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": _proof(
                '{"alg":"HS256","typ":"dpop+jwt","jwk":{"kty":"oct","k":"$k"}}',
                "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0",
            )
            + ".c2ln",
            "result": "invalid_dpop_proof",
        },
        {
            "name": "not a JWT",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": "abc",
            "result": "invalid_dpop_proof",
        },
        {
            "name": "too long",
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": _JKT,
            "proof": signed(
                _proof(
                    '{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}',
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYSJ9",
                ),
                _KEY,
            ),
            "result": "invalid_dpop_proof",
        },
        {
            "name": "RFC 9449 §7.1, call with a token",
            "by": "RFC 9449 §7.1, call with a token",
            "now": 1562262618,
            "method": "GET",
            "url": "https://resource.example.org/protectedresource",
            "token": "Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU",
            "jkt": "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I",
            "proof": "eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA",
            "result": "ok",
        },
        {
            "name": "oauth4webapi 3.8.9 ES256",
            "by": "oauth4webapi 3.8.9 ES256",
            "now": 1797918984,
            "method": "POST",
            "url": "https://api.example.com/mcp",
            "token": "at-1.example.token",
            "jkt": "YVNDZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI",
            "proof": "eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YUdfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxSi15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQsImp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A",
            "result": "ok",
        },
        {
            "name": "@modelcontextprotocol/client 2.6.0 ES256",
            "by": "@modelcontextprotocol/client 2.6.0 ES256",
            "now": 1797918984,
            "method": "POST",
            "url": "https://api.example.com/mcp",
            "token": "at-1.example.token",
            "jkt": "MWL0J8RlOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU",
            "proof": "eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLbGdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1ZyIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncFzxaMpsUH7Q",
            "result": "ok",
        },
        {
            "name": "@modelcontextprotocol/client 2.6.0 EdDSA",
            "by": "@modelcontextprotocol/client 2.6.0 EdDSA",
            "now": 1797918984,
            "method": "POST",
            "url": "https://api.example.com/mcp",
            "token": "at-1.example.token",
            "jkt": "KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5YiQ1cI",
            "proof": "eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkMjU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZpUEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLTNFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9OoUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA893i7OTJLupPEyDQ",
            "result": "ok",
        },
    ],
    "description": "DPoP proofs (RFC 9449). A checker with a window of 300 seconds, no nonce and a "
    "fresh replay guard gives result for each case: ok, or the error name of the "
    "challenge. jkt is cnf.jkt of the token, empty for a token without cnf. "
    "privateKey signs the valid cases; a sender with it and the clock at now writes a "
    "header with typ and jwk, and the claims htm, htu, iat, jti, ath.",
    "privateKey": {
        "kty": "OKP",
        "crv": "Ed25519",
        "x": _X,
        "d": _D,
    },
    "publicKey": {
        "kty": "OKP",
        "crv": "Ed25519",
        "x": _X,
    },
    "targets": [
        {"address": "https://api.example.com", "htu": "https://api.example.com/"},
        {"address": "HTTPS://API.Example.com:443/a?b=1#c", "htu": "https://api.example.com/a"},
        {"address": "http://localhost:80/a", "htu": "http://localhost/a"},
        {"address": "http://localhost:8080/a/", "htu": "http://localhost:8080/a/"},
        {
            "address": "https://api.example.com/a%2Fb/%7e%20x",
            "htu": "https://api.example.com/a%2Fb/~%20x",
        },
    ],
    "thumbprint": _JKT,
    "token": "at-1.example.token",
    "window": 300,
}


@pytest.mark.parametrize("case", _FILE["cases"], ids=lambda c: c["name"])
def test_DPoPVectors(case: dict) -> None:
    clock = Clock(case["now"])
    checker = ZitadelDPoPChecker(
        ZitadelReplayGuard(ZitadelMemoryCache(clock=clock)),
        window_seconds=_FILE["window"],
        clock=clock,
    )
    headers = Headers({"authorization": f"DPoP {case['token']}"})
    if case.get("proof") is not None:
        proofs = case["proof"] if isinstance(case["proof"], list) else [case["proof"]]
        for proof in proofs:
            headers.add("dpop", proof)
    request = Request(case["url"], case["method"], headers)
    claims = {"cnf": {"jkt": case["jkt"]}} if case.get("jkt") else {}
    try:
        checker.check(request, claims)
        result = "ok"
    except ZitadelAuthError as error:
        result = error.server_error
    assert result == case["result"]


_URL = "https://api.example.com/orders"


def _dpop(**options):  # type: ignore[no-untyped-def]
    clock = ZitadelFixedClock()
    sender = ZitadelDPoPSender(fake_signer(), clock=clock)
    options.setdefault("clock", clock)
    checker = ZitadelDPoPChecker(ZitadelReplayGuard(ZitadelMemoryCache(clock=clock)), **options)
    token = ZitadelAccessToken("tok")
    claims = {"cnf": {"jkt": sender.thumbprint()}}
    return clock, sender, checker, token, claims


def _check_code(checker, request, claims):  # type: ignore[no-untyped-def]
    try:
        checker.check(request, claims)
    except ZitadelAuthError as error:
        return error.server_error
    return None


def test_DPoPSender() -> None:
    _, sender, checker, token, claims = _dpop()
    out = sender.prove(Request(_URL), token)
    assert out.headers.get("authorization") == "DPoP tok" and sender.algorithm() == "ES256"
    assert _check_code(checker, out, claims) is None
    assert "authorization" not in sender.prove(Request(_URL), None).headers


def test_AProofWorksOnce() -> None:
    _, sender, checker, token, claims = _dpop()
    out = sender.prove(Request(_URL), token)
    checker.check(out, claims)
    with pytest.raises(ZitadelAuthError) as raised:
        checker.check(out, claims)
    assert raised.value.code == "proof_repeated"


def _limit_check(checker, sender, token, claims, method="GET"):  # type: ignore[no-untyped-def]
    out = sender.prove(Request(_URL), token)
    checker.check(Request(_URL, method, out.headers), claims)


def test_AUserHoldsALimitedNumberOfProofs_refuses_the_next_proof_of_that_user_and_client_only() -> (
    None
):
    _, sender, checker, token, claims = _dpop(max_proofs_per_user=1)
    alice = {**claims, "sub": "alice", "client_id": "web"}
    used = sender.prove(Request(_URL), token)
    checker.check(used, alice)
    with pytest.raises(ZitadelAuthError) as raised:
        _limit_check(checker, sender, token, alice)
    assert (raised.value.code, raised.value.http_status) == ("proof_limit_reached", 429)
    with pytest.raises(ZitadelAuthError, match="proof_repeated"):
        checker.check(used, alice)
    _limit_check(checker, sender, token, {**alice, "sub": "bob"})
    _limit_check(checker, sender, token, {**alice, "client_id": "cli"})


def test_AUserHoldsALimitedNumberOfProofs_counts_tokens_without_a_subject_against_their_key() -> (
    None
):
    _, sender, checker, token, claims = _dpop(max_proofs_per_user=1)
    _limit_check(checker, sender, token, claims)
    with pytest.raises(ZitadelAuthError, match="proof_limit_reached"):
        _limit_check(checker, sender, token, claims)
    _limit_check(checker, sender, token, {**claims, "sub": "alice", "client_id": "web"})


def test_AUserHoldsALimitedNumberOfProofs_keeps_a_separate_limit_for_each_issuer() -> None:
    _, sender, checker, token, claims = _dpop(max_proofs_per_user=1)
    for user in ({**claims, "sub": "alice", "client_id": "web"}, claims):
        one = {**user, "iss": "https://a.example"}
        _limit_check(checker, sender, token, one)
        with pytest.raises(ZitadelAuthError, match="proof_limit_reached"):
            _limit_check(checker, sender, token, one)
        _limit_check(checker, sender, token, {**user, "iss": "https://b.example"})


def test_AUserHoldsALimitedNumberOfProofs_does_not_count_a_refused_proof() -> None:
    _, sender, checker, token, claims = _dpop(max_proofs_per_user=1)
    with pytest.raises(ZitadelAuthError, match="proof_invalid"):
        _limit_check(checker, sender, token, claims, "PUT")
    _limit_check(checker, sender, token, claims)


def test_AUserHoldsALimitedNumberOfProofs_stores_only_the_hash_of_the_owner() -> None:
    owners: list[str] = []

    class Recording(ZitadelMemoryCache):
        def add_within_limit(
            self, key: str, life_seconds: float, quota: ZitadelQuota
        ) -> ZitadelAddOutcome:
            owners.append(quota.owner)
            return "added"

    clock, sender, _, token, claims = _dpop()
    checker = ZitadelDPoPChecker(ZitadelReplayGuard(Recording()), clock=clock)
    user = {
        **claims,
        "iss": 'https://a.example/<é>&"',
        "sub": '<a>&/é\u2028\b\x01"\\',
        "client_id": "",
    }
    _limit_check(checker, sender, token, user)
    raw = '["sub","https://a.example/<é>&\\"","<a>&/é\u2028\\b\\u0001\\"\\\\",""]'
    digest = hashlib.sha256(raw.encode()).digest()
    assert owners == [f"zitadel:replay:owner:{b64url(digest)}"]


def test_AUserHoldsALimitedNumberOfProofs_frees_room_when_a_proof_expires() -> None:
    clock, sender, checker, token, claims = _dpop(max_proofs_per_user=1)
    _limit_check(checker, sender, token, claims)
    clock.advance(301)
    _limit_check(checker, sender, token, claims)


def test_AUserHoldsALimitedNumberOfProofs_holds_5000_proofs_by_default() -> None:
    assert _dpop()[2].max_proofs_per_user == 5000
    assert _dpop(max_proofs_per_user=7)[2].max_proofs_per_user == 7


def test_AProofNeedsOneTokenOfTheDPoPScheme() -> None:
    _, sender, checker, token, claims = _dpop()
    out = sender.prove(Request(_URL), token)
    for value, name in (
        ("Bearer tok", "invalid_token"),
        ("DPoP tok, DPoP tok", "invalid_dpop_proof"),
        ("DPoP other", "invalid_dpop_proof"),
    ):
        headers = out.headers.copy()
        headers.set("authorization", value)
        assert _check_code(checker, Request(_URL, "GET", headers), claims) == name
    assert _check_code(checker, out, {}) == "invalid_token"


def test_DPoPTargets() -> None:
    _, sender, checker, token, claims = _dpop()
    out = sender.prove(Request(_URL + "?a=1"), token)
    for url, method in (("https://api.example.com/other", "GET"), (_URL, "POST")):
        moved = Request(url, method, out.headers)
        assert _check_code(checker, moved, claims) == "invalid_dpop_proof"
    assert _check_code(checker, Request(_URL + "?b=2", "GET", out.headers), claims) is None
    for case in _FILE["targets"]:
        assert dpop._target(case["address"]) == case["htu"], case["address"]


def test_DPoPNonce() -> None:
    clock = ZitadelFixedClock()
    sealer = ZitadelSealer([ZitadelSecret("n" * 32)])
    _, sender, checker, token, claims = _dpop(nonce=sealer)
    with pytest.raises(ZitadelAuthError) as raised:
        checker.check(sender.prove(Request(_URL), token), claims)
    assert raised.value.server_error == "use_dpop_nonce"
    nonce = raised.value.headers.get("dpop-nonce")  # type: ignore[attr-defined]
    assert not list(checker.check(sender.prove(Request(_URL), token, nonce), claims))
    assert clock.now()


def test_DPoPConfiguration() -> None:
    replay = ZitadelReplayGuard(ZitadelMemoryCache())
    for options in ({"window_seconds": 301}, {"window_seconds": 0}, {"algorithms": ["HS256"]}):
        with pytest.raises(ZitadelAuthError):
            ZitadelDPoPChecker(replay, **options)
    with pytest.raises(ZitadelAuthError):
        ZitadelDPoPSender(None)  # type: ignore[arg-type]


def test_DPoPCheckerContract() -> None:
    clock, sender, checker, token, claims = _dpop()
    for case in proof_checker_contract(
        lambda: checker, claims, lambda: sender.prove(Request(_URL), token)
    ):
        case.run()


def test_DPoPSender_signs_the_method_the_address_the_token_and_the_nonce() -> None:
    _, sender, _, token, _ = _dpop()
    out = sender.prove(Request(_URL + "?a=1", "POST"), token, "n-1")
    claims = ZitadelJwt.peek(out.headers.get("dpop") or "")
    assert (claims["htm"], claims["htu"], claims["nonce"]) == ("POST", _URL, "n-1")
    assert claims["iat"] and claims["jti"]
    assert claims["ath"] == b64url(hashlib.sha256(b"tok").digest())


@pytest.mark.parametrize(
    ("address", "htu"),
    [
        ("https://a.example/%24%26%2B%3A%3D%40", "https://a.example/$&+:=@"),
        ("https://a.example/!*'();,", "https://a.example/%21%2A%27%28%29%3B%2C"),
        ("https://a.example/%ff%c3%a9", "https://a.example/%FF%C3%A9"),
    ],
)
def test_DPoPTargets_escapes_the_path_as_the_other_libraries_do(address: str, htu: str) -> None:
    assert dpop._target(address) == htu


class _Down(ZitadelMemoryCache):
    def add_within_limit(
        self, key: str, life_seconds: float, quota: ZitadelQuota
    ) -> ZitadelAddOutcome:
        raise OSError("down")


def test_AProofWorksOnce_fails_closed_with_a_cache_that_fails() -> None:
    clock, sender, _, token, claims = _dpop()
    down = ZitadelDPoPChecker(ZitadelReplayGuard(_Down()), clock=clock)
    out = sender.prove(Request(_URL), token)
    with pytest.raises(ZitadelAuthError, match="store_unavailable"):
        down.check(out, claims)


def test_AProofNeedsOneTokenOfTheDPoPScheme_refuses_a_cnf_claim_that_is_no_object() -> None:
    _, sender, checker, token, _ = _dpop()
    out = sender.prove(Request(_URL), token)
    assert _check_code(checker, out, {"cnf": "x"}) == "invalid_token"


def test_AProofNeedsOneTokenOfTheDPoPScheme_refuses_an_iat_beyond_any_float() -> None:
    _, _, checker, _, claims = _dpop()
    header = {"typ": "dpop+jwt", "alg": "EdDSA", "jwk": {"kty": "OKP", "crv": "Ed25519", "x": _X}}
    body = {"htm": "GET", "htu": _URL, "iat": 10**400, "jti": "j"}
    proof = signed(f"{b64url(to_json(header))}.{b64url(to_json(body))}", _KEY)
    headers = Headers({"authorization": "DPoP tok", "dpop": proof})
    assert _check_code(checker, Request(_URL, "GET", headers), claims) == "invalid_dpop_proof"


@pytest.mark.parametrize(
    ("authorization", "want"),
    [
        ("Bearer a", dpop.SentToken("Bearer", "a")),
        ("dpop a", dpop.SentToken("DPoP", "a")),
        ("DPoP  a", dpop.SentToken("DPoP", "a")),
        ("Basic a", dpop.SentToken()),
        ("DPoP", dpop.SentToken("DPoP", invalid=True)),
        ("DPoP a, b", dpop.SentToken("DPoP", invalid=True)),
        ("Basic a, Bearer b", dpop.SentToken("Bearer", invalid=True)),
    ],
)
def test_AProofNeedsOneTokenOfTheDPoPScheme_reads_the_token_of(
    authorization: str, want: dpop.SentToken
) -> None:
    headers = Headers({"authorization": authorization})
    assert dpop.read_token(Request("https://a.example/", "GET", headers)) == want


@pytest.mark.parametrize(
    ("authorization", "want"),
    [
        ("Bearer", True),
        ("bearer tok", True),
        ("DPoP ", True),
        ("DPoP a, b", True),
        ("Basic a", False),
        ("Basicbearer a", False),
        ("", False),
    ],
)
def test_ACarriedTokenIsTheSchemeAlone_is_detected_in_any_header(
    authorization: str, want: bool
) -> None:
    request = Request("https://a.example/", "GET", Headers({"authorization": authorization}))
    assert dpop.carries_token(request) is want


def test_ACarriedTokenIsTheSchemeAlone_is_found_in_a_second_header() -> None:
    headers = Headers([("authorization", "Basic a"), ("authorization", "DPoP tok")])
    assert dpop.carries_token(Request("https://a.example/", "GET", headers))


def test_AProofNeedsOneTokenOfTheDPoPScheme_gives_a_checker_the_public_address() -> None:
    request = Request("http://10.0.0.1:8080/a%2Fb?c=1", "POST", Headers(), b"x")
    seen = dpop.public_request(request, "https://api.example.com/base")
    assert seen.url == "https://api.example.com/a%2Fb?c=1"
    assert seen.body == b"x"


def test_AProofNeedsOneTokenOfTheDPoPScheme_offers_bearer_only_without_a_DPoP_checker() -> None:
    found = dpop.binding_challenges({"error": "invalid_token"}, "DPoP", [])
    assert found == [ZitadelChallenge(error="invalid_token")]


class _Scheme:
    binds_key = True
    allow_bearer = False
    algorithms = ("ES256",)

    def check(self, request: Request, claims: object) -> Headers:
        return Headers()


def test_AProofNeedsOneTokenOfTheDPoPScheme_knows_a_checker_of_its_own() -> None:
    assert dpop.allows_bearer([_Scheme()]) is False
    assert dpop.binding_challenges({}, "DPoP", [_Scheme()])[0].scheme == "DPoP"


@pytest.mark.parametrize(
    "options",
    [
        {"algorithms": ["none"]},
        {"algorithms": []},
        {"nonce": object()},
        {"max_proofs_per_user": 0},
        {"max_proofs_per_user": -1},
        {"max_proofs_per_user": 1.5},
        {"max_proofs_per_user": float("inf")},
        {"max_proofs_per_user": float("nan")},
    ],
    ids=[
        "none",
        "no algorithm",
        "no sealer",
        "a limit of no proofs",
        "a negative limit",
        "a part of a proof",
        "an endless limit",
        "a limit that is no number",
    ],
)
def test_DPoPConfiguration_refuses(options: dict) -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelDPoPChecker(ZitadelReplayGuard(ZitadelMemoryCache()), **options)


def test_DPoPConfiguration_needs_a_replay_guard() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelDPoPChecker(None)  # type: ignore[arg-type]


def test_DPoPConfiguration_accepts_only_its_algorithms() -> None:
    _, sender, checker, token, claims = _dpop(algorithms=["ES256"], allow_bearer=True)
    assert (checker.allow_bearer, checker.algorithms, checker.binds_key) == (True, ("ES256",), True)
    _, _, other, _, _ = _dpop(algorithms=["RS256"])
    out = sender.prove(Request(_URL), token)
    assert _check_code(other, out, claims) == "invalid_dpop_proof"


@pytest.mark.parametrize("algorithm", ["RS256", "ES384"])
def test_DPoPConfiguration_refuses_a_sender_key_for(algorithm: str) -> None:
    key = (
        rsa.generate_private_key(65537, 2048)
        if algorithm == "RS256"
        else ec.generate_private_key(ec.SECP384R1())
    )
    signer = ZitadelPemSigner(pem_of(key), algorithm=algorithm)
    with pytest.raises(ZitadelAuthError, match="dpop"):
        ZitadelDPoPSender(signer)


def _refusal(work: Callable[[], object]) -> ZitadelAuthError:
    with pytest.raises(ZitadelAuthError) as raised:
        work()
    return raised.value


def test_DPoPSender_names_its_key_and_algorithm() -> None:
    sender = ZitadelDPoPSender(
        ZitadelPemSigner(pem_of(_KEY), algorithm="EdDSA"), clock=ZitadelFixedClock()
    )
    assert sender.thumbprint() == _JKT
    assert sender.algorithm() == "EdDSA"


def test_AProofWorksOnce_keeps_a_used_proof_as_long_as_it_is_fresh() -> None:
    clock, sender, checker, token, claims = _dpop()
    clock.advance(300)
    out = sender.prove(Request(_URL), token)
    clock.advance(-300)
    assert _check_code(checker, Request(_URL, "PUT", out.headers), claims) == "invalid_dpop_proof"
    checker.check(out, claims)
    for later in (0, 600):
        clock.advance(later)
        error = _refusal(lambda: checker.check(out, claims))
        assert (error.code, error.server_error) == ("proof_repeated", "invalid_dpop_proof")


def test_DPoPNonce_asks_for_its_own_nonce_and_renews_it_after_half_a_window() -> None:
    sealer = ZitadelSealer([ZitadelSecret("n" * 32)])
    clock, sender, checker, token, claims = _dpop(nonce=sealer)

    def ask(nonce: str | None = None) -> Headers:
        return checker.check(sender.prove(Request(_URL), token, nonce), claims)

    first = _refusal(lambda: ask())
    assert first.server_error == "use_dpop_nonce"
    fresh = first.headers.get("dpop-nonce")  # type: ignore[attr-defined]
    assert fresh is not None
    assert sealer.open("dpop-nonce", fresh) == str(int(clock.now()))
    assert ask(fresh).get("dpop-nonce") is None
    assert _refusal(lambda: ask("forged")).server_error == "use_dpop_nonce"
    clock.advance(180)
    assert ask(fresh).get("dpop-nonce") is not None
    clock.advance(180)
    expired = _refusal(lambda: ask(fresh))
    assert expired.server_error == "use_dpop_nonce"
    assert expired.headers.get("dpop-nonce") is not None  # type: ignore[attr-defined]


def _second_proof(headers: Headers) -> None:
    headers.add("dpop", headers.get("dpop") or "")


def _without_token(headers: Headers) -> None:
    headers.delete("authorization")


def _second_token(headers: Headers) -> None:
    headers.add("authorization", "DPoP tok")


@pytest.mark.parametrize("change", [_second_proof, _without_token, _second_token])
def test_AProofNeedsOneTokenOfTheDPoPScheme_refuses_a_second_proof_no_token_and_a_second_token(
    change: Callable[[Headers], None],
) -> None:
    _, sender, checker, token, claims = _dpop()
    headers = sender.prove(Request(_URL), token).headers
    change(headers)
    assert _check_code(checker, Request(_URL, "GET", headers), claims) == "invalid_dpop_proof"
