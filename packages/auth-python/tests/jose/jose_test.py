import json
import os
import time

import pytest
from cryptography.hazmat.primitives import serialization
from cryptography.hazmat.primitives.asymmetric import ec, ed25519, rsa
from helpers import Clock, code_of, coordinates, encrypted, pem_of, signed

import zitadel_auth.jose as jose_package
from zitadel_auth.failure.failure import ZitadelAuthError
from zitadel_auth.internal.text import b64url, from_b64url, to_json
from zitadel_auth.jose.jose import (
    STANDARD_ALGORITHMS,
    ZitadelJwt,
    ZitadelKeyFileSigner,
    ZitadelPemDecrypter,
    ZitadelPemSigner,
    ZitadelPublicKey,
    ZitadelThumbprint,
)

_REFUSED = ec.generate_private_key(ec.SECP256R1())
_REFUSED_D = b64url(_REFUSED.private_numbers().private_value.to_bytes(32, "big"))
_POINT = b"".join(from_b64url(value) for value in coordinates(_REFUSED).values())
_SHIFTED = {"x": b64url(_POINT[:31]), "y": b64url(_POINT[31:])}

_JWT = {
    "audience": "https://api.example.com",
    "cases": [
        {
            "name": "RS256",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg",
            "error": None,
        },
        {
            "name": "ES256",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLTEiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.tK695EuLDt43C_WLGFkudOYUlmKdQKeni8w-yZ7hw2l1_sg20c24rQXixoVzfXG-uVF0ZR6uFZs3pV8v5MXLFQ",
            "error": None,
        },
        {
            "name": "v4 type JWT",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.MHaHi5OB-pOhWsTM3lJ0t-soiusMvyVDYJWuMnUh_yzRf-5MtVV78DqfvGB4cvsI3CMQqXSPOycXvC0s6LUAk7Ob8DOr1H9VlXxOaTMokRFf46yje4MeTxNRzh9oMfd0cxBnQ-TztDfjRDGxWMdelXNT1LIjJOYW8fDVmWlLUyXehjgeo_HNZ-TEXMtlnDNL9WIvUv_4KH_nnHC55kTtBKjzPm_xUlS_1xSC_Islhp8vQPBe_eCLIRUWPSwZbbGsObxGHufJkRSpPfuVg6GVDVj-UPad4HflxQ55jjCykVlkWXCnksWSQHQ0FeiAhvIQrDn7oQDIGLU9Ti1pli6-Fw",
            "error": None,
        },
        {
            "name": "expired",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTI4MDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.mn0vLDaWdEL8naotS4qekD9qADaJcs6KmYV57RMAmLw7BeEFp8vKOHOcgLD-aBalxTmGsEyjiIqZsAHrUrQjo7dyVj1_y6FuvIEOIqqHHAe96N0k_lj7fhKWWMcEJdX5NQYrsEWsigqScQ-0-h4ecLGZrpro2xoVQ9m6tfgxnsUxHS8mDvVnfKreEH58DNKcavoNOIZ3PYYaYZM5nbpRUAthw88iIGe4WXWpyBL0vmrpKFSg40-KSQqquJSfeqY3HNDJEpIqni_1BsBEFnA4EuZjWsG5j4PaCv3A7pwdXmFTYGnB66wFYe_6f6ZJYf93H9tf__fQgmwgS69_6HlNug",
            "error": "token_expired",
        },
        {
            "name": "not yet valid",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibmJmIjoxODAwMDAzNjAwLCJzdWIiOiJhZGEifQ.Gc235ZhxkDAE9x2YtudtROajqx-OxV5Jl7ASWRsU2h-utEdCyBguMtl7wFuPxf4z5UauPRBhFsaOAfu3D38YtFaAZ0njI0j61uq_PC6f5_E1a8laeYAXsnZZHdufgRVMFeBZyUDfzGKg4P07oiXKGgFcUM5fe93EISrJZ1W-IhVJNMEoYs-GL7vX4Bh6BClifL8Ur9_syB8pan4LqAcbkL4HgZ4LWXKpBy_W3o-NwtKmqfJtnbGRNnOrXKiX2gEnR2823ForaEzlDEOISgMM-G0nqWREherhglREr9rf6D2jx0DiXcxIXKZ4Y0v-p0JOWaiQE8jLDJaW8B85_u66qQ",
            "error": "token_invalid",
        },
        {
            "name": "changed claims",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiZXZlIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg",
            "error": "token_invalid",
        },
        {
            "name": "wrong key",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.RoPTK5Fc_tjRyB3S1vJtKbqC4DYQNelZqjcs5fCwMVmfwykXOBQw406BZmGQgHFWKeuRJGycwV3PjoiCzL5myGmuNtfHuudN-hvNRflrtHbFgHbF0hPSBj2oFZM7hwQnsQYNaWhhKIQgvAZEQErKDXcHSydEapzp5Pa-ArnmQ_LBLezoxVVxqVI_jr22Gt666v489H9P4wpZZ_NtjbSmMmJL9t0vPLhmPArQeQTOJX4kZ49XRgcdTxx2kRQweBzfC6FFQ7knLGzcgIw73J9JmzuKxzpS_AQD75Oh-FG0khQzA2cmBUxFnFNqD-RzvrUfXlmw5_GhwGZnieAxo6lJdA",
            "error": "token_invalid",
        },
        {
            "name": "wrong issuer",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dR4KE7nRf_88Rw9K_FyRr_v0Tq07kZ-hlT9F8cYcT0dvDTJUK7MIomz1YImQHsq1KiDzm7AzOK1kq6yKDUpZrNMChxoMyF3XVarCu0t3owYzoREug94BDw_s1udPPalmXwG9MzDuuSbkyd-TS-KlYa8wP8DPOiOcvvxkqbK8hvkh6cT-p2Qv4n0cPIl8I-U3k9NP1MrFDK4OsXHQtxfb8XEjBI3cprs1c5-4OeJKjAbv_lx49LBQibesRBCDbaogQWSNzlhr79dP17i7KvY6s0GnEIXshpzwtd0lnBVgv3wISPSLUfsLKaBim4O0UlTGeBybj1u14DBA3SPw2Sx7Cg",
            "error": "token_invalid",
        },
        {
            "name": "wrong audience",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJodHRwczovL290aGVyLmV4YW1wbGUuY29tIiwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ZI4_56ZwlmiTgBdAWi778Y9uWZkRO7BOIO2sf_UE0ln_PhAOf5vpts4VnqqB8oVKPgF4wZjjEElQzW_TiOFj47VVAVMw_OAXYfRkqXGh6pnfBWD9h3bm2X4LaR8-Fy-n8-9yN5f-RI7D73cu5Ji8X6yPO2fRnE9SEJEz7t7y6kKHfdy2IToSbjFswx9okZBE1t7z5UZ0GHWib-7esvGUb5onENIoHkmXXBZ4raK2xgH4olzf0YiBbHMsAQLdtsYjYRbs55tmoiF7TB0YAViH7RP1oF_EnoKkhah7v9gORapLnujIhjRHzNsqA0AmIvYmGWfxYDaKgNipud33BDBZdg",
            "error": "token_invalid",
        },
        {
            "name": "ID token",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibm9uY2UiOiJuIiwic3ViIjoiYWRhIn0.FQawvjFLXzVt8smtuzDYN_2inY_iF2BdsefqC9JhDCpW_9BuAu8gM_4oe_Hy0zeU_IfhfyfStbLbEoBuLAyxriOzOd0_tfTkRJPJrg_8nPw_IurIdkFlnZ3heohQhGQArLaa5zV2LxPUtk197u4FGZr7FHSHVSkzgxPaGWXAC2ydJgWfu8nPe-TnTOLjJeKqQJaFxBNVl_QakIUwJeDQLZcsxMJzZ1P3DQ5-oA7tsi2q2JoAw87TnLkB728uk7PsfIvDLFPcBVotAtsuKdCTKYl_VdJ8JyzsQaq0qT57XjMMLcEwjSU4gIiwbM0WLBPIYhbuxJJqh4koDkWh4K-ytQ",
            "error": "token_invalid",
        },
        {
            "name": "logout token",
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.JbxWkjk2GVvhaUCTN9-Q_wHaL8zlUsllTxLVmwy4f6EAVKwVCXfa9cVvMFDItEX7hwCrTGKNd9cvyA4T0lP0KU1TZ6lufFmm9W6DfYsVYjCfqx0JJCQaBvEG9hyuPPQ5NrPoyaDPmr2FupZB5J4SyJ-YH6_LvAuGXawh0iKPoCGa_BtPm43MAt0_P5P7InlHvfzMrMSIN7JU5uK9feKGOQeOP5mBYFZ1uzaKh0Fu-NBgoPErNRotoUiFa-xacGy_OlzKwgCUmvLKZm5Rz9bEcebfKrw0oa4Ahlj7oQ09vW1qxfKCrp1HqiDgMOwvDcuAu13bQcjo2jPaR6N1Zea-RQ",
            "error": "token_invalid",
        },
        {
            "name": "no algorithm",
            "token": "eyJhbGciOiJub25lIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.",
            "error": "token_invalid",
        },
        {
            "name": "public key as HMAC secret",
            "token": "eyJhbGciOiJIUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ffSXO6NGN1XBd5Cs8c4fmehcjLOrmtrUrV-JsGek-N4",
            "error": "token_invalid",
        },
        {"name": "not a token", "token": "abc", "error": "token_invalid"},
        {
            "name": "strict baseline",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.nTbk9OOnYJ0jvnurSd3BYrRGI61N-sP8nogFGkOI8KGjooSMLnDOKPlHmrS1OFIQQliKSk2Do9wK5GfVMyuSSQ",
            "error": None,
        },
        {
            "name": "crit that is null",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCIsImNyaXQiOm51bGx9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0._7Y4Zpe8JQPZ4Ua6XYroX3u46ErH-dpTsSyaDpXXwgemo7HIASzjy7ste7IETnad_nU4qcdv9oD-4gE6pIn9ow",
            "error": "token_invalid",
        },
        {
            "name": "alg in upper case",
            "token": "eyJraWQiOiJlYy1zdHJpY3QiLCJ0eXAiOiJhdCtqd3QiLCJBTEciOiJFUzI1NiJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.YjKLn4WZ9D8GTr7xCWthDsOvtHkW4shrOHDVLyiWN84I_bUc6RvTqOD_mHkTFEkHwMctjWSp_zu75mTZ7buGHQ",
            "error": "token_invalid",
        },
        {
            "name": "padded signature",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hWsYmI6d-aUwV_wSQKSTNWtAyFVNggwuDljhf3FEh_kvrIYv336xi5NfYcs_bSJYJUjV2zH-O2k1zb-hEe4wZg==",
            "error": "token_invalid",
        },
        {
            "name": "line break in the signature",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hgQutUrKo8DjL3ZmUmYrtm1A5vrfjm6X2N8uKGZVZE4l3WFnftLBihjjbz__whzumVl5HJOPdtA9HeM_ix\n"
            "1DzQ",
            "error": "token_invalid",
        },
        {
            "name": "unused bits set in the signature",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.IZDec89YGD9efmUXcDGW42Yq11DJT8IrTBPeseWNvpOfsUZSqdlAPzmZBuOtUwYts3i7RhneSM6O7C83X19wzh",
            "error": "token_invalid",
        },
        {
            "name": "nbf that is a string",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoiMSJ9.ai_Mp53Vp0dKbk3J-svsXbPkANhlzycjKaOP590ccefczk0LnUw1e4AtpO5HL-fcV-N3mhk8K-kRt2gtQNOHTg",
            "error": "token_invalid",
        },
        {
            "name": "iat that is a string",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOiIxIiwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.Y8v0SgabviJGbwrT8L2o77Fk2frM26G4TMMjsudvOisagCJRshvfOx05-VF1oqnAZsvghvsH4Z0MbQwoL67IGQ",
            "error": "token_invalid",
        },
        {
            "name": "four parts",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.9GIx-ICZJ8PZNoUtQ4ClkHauDu08fXcE8uR1WS4FgY8QtSX1-FloEKzkJkt8OotEr_cEY4jlXZg6rlJgNLNVgw.AAAA",
            "error": "token_invalid",
        },
        {
            "name": "nbf that is null",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjpudWxsfQ.zt24t0awf7F7X248ABsg-RRnGo4iNUyVjo4FwgYimkEwny_tApvTXLzzWb5Gbd3t3H4N66yepjX7ZhMFrdeW8Q",
            "error": "token_invalid",
        },
        {
            "name": "PS256",
            "token": "eyJhbGciOiJQUzI1NiIsImtpZCI6InJzYS1wc3MiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.i8akhCCTddl1ifs9SQUK_nIvtMOFn0LlBip1ekHBA-ukf8c0S1PSRQnN8aVxzBBywcgniYJnMfpOUkmfyxtJvVGGl9tZc8_qzPr275h9BYs9DL9zQhoJowRzIWTcYrQjvXxuW9813TPYcN2jeSfHB4L5hO-B1AoIkThf6lDekwKD6FimoUxXGlS2NkHhIJrEIak9-UOfSqPMtr-1MDHHJFxlkn-Qjnx3h4C0tyGUPVy4PwzL5MSkp19K7PT2sTEQqdgXVmMP52Z_a30sklQ_OGV60X5Wjh29vms7XZaXh2MDYdOkFZIYd6ATIU9YrWS1d-xYIrxcgdFqPnTmKVECfQ",
            "error": None,
        },
        {
            "name": "exp that is too large",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxZSszMDAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.91Ns8FrXv02ExlWq6jzseuDzrQ6dmgQU3uNnIJC3YRqQ2bfsSP0jOKjXb-_dmyyX3jj4in3cyZXw0lBlQLnRtw",
            "error": "token_invalid",
        },
        {
            "name": "nbf that is too large",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoxMDAwMDAwMDAwMDAwMDAwMDAwMH0.YI1pswdm4FW0eXmFs7FsiNl95QKGpm5Ysmq5tFVAPgpsaZU4-kmvP77ZPSoIUnk-np89HquKtnW5VeeDZOCzgw",
            "error": "token_invalid",
        },
        {
            "name": "byte order mark before the claims",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.77u_eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.HHctSmqGc7HX3JbE_hzanaFmpLoA8viY9v7oGWj1ULVJb1CksXDTk1Ph7cgRdy2EuoGHqQiWg_tUvH_fuhTyNA",
            "error": "token_invalid",
        },
        {
            "name": "claims that are not UTF-8",
            "token": "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwieCI6Iv8ifQ.Npk5xOu3W7LwfY1KgdoGxwiR-cmlnaCo_XgJwMJDAmAj9I3wvAJVGMDbacZDEx9elWAiYrGUxdUwOhWzNqXwsA",
            "error": "token_invalid",
        },
    ],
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
            },
            {
                "use": "sig",
                "kty": "EC",
                "kid": "ec-1",
                "crv": "P-256",
                "alg": "ES256",
                "x": "DB39wf8werXn6Yahl3T5FmjUe6EJwF3y628cx3TqfOM",
                "y": "sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM",
            },
            {
                "kty": "EC",
                "x": "tXGKNghAtNU_Bo7WnaYnWhtyHK_KNw_vj8oBF2SGsQw",
                "y": "RW4Ty--PcMd2HgXU9a1lLjvlA_DAqizbj5lhxIDFi0A",
                "crv": "P-256",
                "kid": "ec-strict",
                "alg": "ES256",
                "use": "sig",
            },
            {
                "kty": "RSA",
                "n": "xogdEgqp_-mAuiv-uFZIHTyxulbtlF-YwisC7yRliTFR2SbwEWO0YUcBL4H5a7OhLXpbPbMprPirsOUiDC6yLqxyQqS1MktmVImkBFhCASlmcpJ1MlPEnNzlRnmueMIy0qZUSEpEjdpv58ZovnoxXTNdOvL4Xm-jxIgWrL7dFWoEsZPOGbkQy4nMgyeeGJ1k5Ioq7VmCZjXOwuR222V1buat0ZIsVxvJRC5e7lu4ZkFOA1Z8lwi5Aa5WtzZJg0c8nqX79ov3sUruEF10O1xgE9VsA26_WtFYFHdyje_AoHc_Dezga3scUvQndZtzFfArKTImVRF8iEzgVeaynOlllw",
                "e": "AQAB",
                "kid": "rsa-pss",
                "alg": "PS256",
                "use": "sig",
            },
        ]
    },
    "now": 1800000000,
    "refusedKeys": [
        {
            "name": "private member",
            "jwk": {"kty": "EC", "crv": "P-256", **coordinates(_REFUSED), "d": _REFUSED_D},
            "token": signed(
                "eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0",
                _REFUSED,
            ),
        },
        {
            "name": "coordinates of the wrong length",
            "jwk": {"kty": "EC", "crv": "P-256", **_SHIFTED},
            "token": signed(
                "eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0",
                _REFUSED,
            ),
        },
        {
            "name": "padded coordinate",
            "jwk": {
                "kty": "EC",
                "crv": "P-256",
                **coordinates(_REFUSED),
                "x": coordinates(_REFUSED)["x"] + "=",
            },
            "token": signed(
                "eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0",
                _REFUSED,
            ),
        },
        {
            "name": "RSA exponent of one",
            "jwk": {
                "kty": "RSA",
                "n": "prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw",
                "e": "AQ",
            },
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH_____________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg",
        },
        {
            "name": "RSA exponent that is even",
            "jwk": {
                "kty": "RSA",
                "n": "prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw",
                "e": "BA",
            },
            "token": "eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH_____________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg",
        },
    ],
}

_RSA = rsa.generate_private_key(65537, 2048)
_EC = ec.generate_private_key(ec.SECP256R1())
_P384 = ec.generate_private_key(ec.SECP384R1())
_WEAK = rsa.generate_private_key(65537, 1024)


def _as_is(epk: dict) -> dict:
    return epk


def _flipped(part: str) -> str:
    raw = bytearray(from_b64url(part))
    raw[0] ^= 1
    return b64url(bytes(raw))


def _unused_bit(part: str) -> str:
    alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
    return part[:-1] + alphabet[alphabet.index(part[-1]) + 1]


_JWE = {
    "cases": [
        {
            "name": "RSA-OAEP-256 with A256GCM",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "plaintext": "hello",
        },
        {
            "name": "RSA-OAEP-256 with A128CBC-HS256",
            "header": {"alg": "RSA-OAEP-256", "enc": "A128CBC-HS256"},
            "to": _RSA,
            "iv_size": 16,
            "plaintext": None,
        },
        {
            "name": "changed",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "damage": lambda p: [*p[:3], _flipped(p[3]), p[4]],
            "plaintext": None,
        },
        {
            "name": "RSA1_5",
            "header": {"alg": "RSA1_5", "enc": "A256GCM"},
            "to": _RSA,
            "plaintext": None,
        },
        {
            "name": "not encrypted",
            "token": "a.b.c",
            "plaintext": None,
        },
        {
            "name": "ECDH-ES+A256KW with A256GCM",
            "header": {"alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": _as_is},
            "key": "ec",
            "to": _EC,
            "plaintext": "hello",
        },
        {
            "name": "ECDH-ES without key wrap",
            "header": {"alg": "ECDH-ES", "enc": "A256GCM", "epk": _as_is},
            "key": "ec",
            "to": _EC,
            "plaintext": None,
        },
        {
            "name": "ECDH-ES+A256KW with A128GCM",
            "header": {"alg": "ECDH-ES+A256KW", "enc": "A128GCM", "epk": _as_is},
            "key": "ec",
            "to": _EC,
            "size": 16,
            "plaintext": None,
        },
        {
            "name": "apu and apv",
            "header": {
                "alg": "ECDH-ES+A256KW",
                "enc": "A256GCM",
                "epk": _as_is,
                "apu": "c2VuZGVy",
                "apv": "cmVjZWl2ZXI",
            },
            "key": "ec",
            "to": _EC,
            "plaintext": "hello",
        },
        {
            "name": "white space around the token",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "damage": lambda p: ["\n " + p[0], *p[1:4], p[4] + " \r\n"],
            "plaintext": "hello",
        },
        {
            "name": "crit that is null",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM", "crit": None},
            "to": _RSA,
            "plaintext": None,
        },
        {
            "name": "crit that names a header",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM", "crit": ["x"], "x": 1},
            "to": _RSA,
            "plaintext": None,
        },
        {
            "name": "zip",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM", "zip": "DEF"},
            "to": _RSA,
            "plaintext": None,
        },
        {
            "name": "zip that is null",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM", "zip": None},
            "to": _RSA,
            "plaintext": None,
        },
        {
            "name": "tag of 12 bytes",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "damage": lambda p: [*p[:4], b64url(from_b64url(p[4])[:12])],
            "plaintext": None,
        },
        {
            "name": "initial value of 16 bytes",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "iv_size": 16,
            "plaintext": None,
        },
        {
            "name": "content key of 16 bytes",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "size": 16,
            "plaintext": None,
        },
        {
            "name": "alg in lower case",
            "header": {"alg": "rsa-oaep-256", "enc": "A256GCM"},
            "to": _RSA,
            "plaintext": None,
        },
        {
            "name": "enc in upper case",
            "header": {"alg": "RSA-OAEP-256", "ENC": "A256GCM"},
            "to": _RSA,
            "plaintext": None,
        },
        {
            "name": "four parts",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "damage": lambda p: p[:4],
            "plaintext": None,
        },
        {
            "name": "six parts",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "damage": lambda p: [*p, "AAAA"],
            "plaintext": None,
        },
        {
            "name": "header that is a list",
            "header": [],
            "to": _RSA,
            "plaintext": None,
        },
        {
            "name": "padding",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "damage": lambda p: [*p[:4], p[4] + "=="],
            "plaintext": None,
        },
        {
            "name": "line break in a part",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "damage": lambda p: [*p[:3], p[3][:2] + "\n" + p[3][2:], p[4]],
            "plaintext": None,
        },
        {
            "name": "unused bits set",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "to": _RSA,
            "damage": lambda p: [*p[:4], _unused_bit(p[4])],
            "plaintext": None,
        },
        {
            "name": "RSA algorithm for an EC key",
            "header": {"alg": "RSA-OAEP-256", "enc": "A256GCM"},
            "key": "ec",
            "to": _RSA,
            "plaintext": None,
        },
        {
            "name": "EC algorithm for an RSA key",
            "header": {"alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": _as_is},
            "to": _EC,
            "plaintext": None,
        },
        {
            "name": "epk that is missing",
            "header": {"alg": "ECDH-ES+A256KW", "enc": "A256GCM"},
            "key": "ec",
            "to": _EC,
            "plaintext": None,
        },
        {
            "name": "epk of another key type",
            "header": {
                "alg": "ECDH-ES+A256KW",
                "enc": "A256GCM",
                "epk": lambda epk: {**epk, "kty": "RSA"},
            },
            "key": "ec",
            "to": _EC,
            "plaintext": None,
        },
        {
            "name": "epk that names another curve",
            "header": {
                "alg": "ECDH-ES+A256KW",
                "enc": "A256GCM",
                "epk": lambda epk: {**epk, "crv": "P-384"},
            },
            "key": "ec",
            "to": _EC,
            "plaintext": None,
        },
        {
            "name": "epk on P-384",
            "header": {
                "alg": "ECDH-ES+A256KW",
                "enc": "A256GCM",
                "epk": lambda epk: {**epk, "crv": "P-384", **coordinates(_P384)},
            },
            "key": "ec",
            "to": _EC,
            "plaintext": None,
        },
        {
            "name": "epk with a private member",
            "header": {
                "alg": "ECDH-ES+A256KW",
                "enc": "A256GCM",
                "epk": lambda epk: {**epk, "d": b64url(os.urandom(1))},
            },
            "key": "ec",
            "to": _EC,
            "plaintext": None,
        },
        {
            "name": "epk with a coordinate that is a list",
            "header": {
                "alg": "ECDH-ES+A256KW",
                "enc": "A256GCM",
                "epk": lambda epk: {**epk, "x": [epk["x"]]},
            },
            "key": "ec",
            "to": _EC,
            "plaintext": None,
        },
        {
            "name": "epk that is not on the curve",
            "header": {
                "alg": "ECDH-ES+A256KW",
                "enc": "A256GCM",
                "epk": lambda epk: {**epk, "y": b64url(bytes([1]) * 32)},
            },
            "key": "ec",
            "to": _EC,
            "plaintext": None,
        },
        {
            "name": "wrapped key changed",
            "header": {"alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": _as_is},
            "key": "ec",
            "to": _EC,
            "damage": lambda p: [p[0], _flipped(p[1]), *p[2:]],
            "plaintext": None,
        },
        {
            "name": "apu that is a number",
            "header": {"alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": _as_is, "apu": 1},
            "key": "ec",
            "to": _EC,
            "plaintext": None,
        },
        {
            "name": "apu that is not base64url",
            "header": {"alg": "ECDH-ES+A256KW", "enc": "A256GCM", "epk": _as_is, "apu": "!"},
            "key": "ec",
            "to": _EC,
            "plaintext": None,
        },
    ],
}


def _jwe(case: dict) -> str:
    if "token" in case:
        return case["token"]
    parts = encrypted(
        case["header"],
        case["to"],
        size=case.get("size", 32),
        iv_size=case.get("iv_size", 12),
    )
    return ".".join(case.get("damage", lambda same: same)(parts))


_THUMBPRINT_DATA = {
    "cases": [
        {
            "jwk": {
                "kty": "RSA",
                "n": "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw",
                "e": "AQAB",
                "alg": "RS256",
                "kid": "2011-04-29",
            },
            "thumbprint": "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs",
        }
    ]
}


def _keys(jwks: list[dict]) -> list[ZitadelPublicKey]:
    return [
        ZitadelPublicKey(
            jwk=k, algorithm="RS256" if k["kty"] == "RSA" else "ES256", key_id=k.get("kid")
        )
        for k in jwks
    ]


def _outcome(token: str, keys: list[ZitadelPublicKey]) -> str | None:
    try:
        ZitadelJwt(clock=Clock(_JWT["now"])).verify(token, lambda kid: keys)
    except ZitadelAuthError as error:
        return str(error.code)
    return None


@pytest.mark.parametrize("case", _JWT["refusedKeys"], ids=lambda c: c["name"])
def test_RefusedKeys(case: dict) -> None:
    assert _outcome(case["token"], _keys([case["jwk"]])) == "token_invalid"


@pytest.mark.parametrize("case", _JWE["cases"], ids=lambda c: c["name"])
def test_JWEVectors(case: dict) -> None:
    decrypter = (
        ZitadelPemDecrypter(pem_of(_EC), algorithm="ECDH-ES+A256KW")
        if case.get("key") == "ec"
        else ZitadelPemDecrypter(pem_of(_RSA))
    )
    token = _jwe(case)
    if case["plaintext"] is None:
        with pytest.raises(ZitadelAuthError):
            decrypter.decrypt(token)
    else:
        assert decrypter.decrypt(token) == case["plaintext"]


def test_PEMDecrypter() -> None:
    weak = pem_of(_WEAK)
    with pytest.raises(ZitadelAuthError):
        ZitadelPemDecrypter(weak)


@pytest.mark.parametrize("case", _THUMBPRINT_DATA["cases"])
def test_ThumbprintVectors(case: dict) -> None:
    assert (
        ZitadelThumbprint.of(ZitadelPublicKey(jwk=case["jwk"], algorithm="")) == case["thumbprint"]
    )


def _signer(algorithm: str) -> ZitadelPemSigner:
    if algorithm in ("RS256", "PS256"):
        key = rsa.generate_private_key(65537, 2048)
    elif algorithm == "EdDSA":
        key = ed25519.Ed25519PrivateKey.generate()
    else:
        curve = ec.SECP256R1() if algorithm == "ES256" else ec.SECP384R1()
        key = ec.generate_private_key(curve)
    pem = key.private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    )
    return ZitadelPemSigner(pem.decode(), algorithm=algorithm, key_id="k")


def _refusal(token: str, key: ZitadelPemSigner, **options) -> str:  # type: ignore[no-untyped-def]
    try:
        ZitadelJwt().verify(token, lambda kid: [key.public_key()], **options)
    except ZitadelAuthError as error:
        return str(error.code)
    return ""


def test_SignAndVerifyEveryAlgorithm() -> None:
    for algorithm in ("RS256", "PS256", "ES256", "ES384", "EdDSA"):
        signer = _signer(algorithm)
        token = ZitadelJwt().sign({"sub": "a"}, signer)
        claims = ZitadelJwt().verify(token, lambda kid: [signer.public_key()], require_expiry=False)
        assert claims["sub"] == "a", algorithm


def test_ParseRefusesBadTokens() -> None:
    key = _signer("ES256")
    for token in ("", "a", "a.b", "a.b.c", "!!.!!.!!", "a.b.c.d.e"):
        assert _refusal(token, key) == "token_invalid", token
    for depth in [65, 100_000]:
        claims = b64url('{"a":' + "[" * depth + "]" * depth + "}")
        with pytest.raises(ZitadelAuthError, match="token_invalid"):
            ZitadelJwt.peek(f"e30.{claims}.c2ln")


def test_VerifyRefusesNoneAndCritical() -> None:
    key = _signer("ES256")
    none = f"{b64url(to_json({'alg': 'none'}))}.{b64url(to_json({'sub': 'a'}))}."
    critical = ZitadelJwt().sign({"sub": "a"}, key, {"crit": ["x"]})
    assert _refusal(none, key) == _refusal(critical, key) == "token_invalid"


def test_CheckTime() -> None:
    key = _signer("ES256")
    now = int(time.time())
    jwt = ZitadelJwt()
    assert _refusal(jwt.sign({"exp": now - 120}, key), key) == "token_expired"
    assert _refusal(jwt.sign({"exp": now - 30}, key), key) == ""
    for claims in ({}, {"exp": "1"}, {"exp": now + 60, "nbf": now + 120}):
        assert _refusal(jwt.sign(claims, key), key) == "token_invalid", claims


def test_Claims() -> None:
    key = _signer("ES256")
    token = ZitadelJwt().sign({"iss": "i", "aud": ["a"], "exp": time.time() + 60}, key)
    assert _refusal(token, key, issuer="i", audiences=["a"]) == ""
    assert _refusal(token, key, issuer="x") == "token_invalid"
    assert _refusal(token, key, audiences=["x"]) == "token_invalid"
    assert _refusal(token, key, types=["at+jwt"]) == "token_invalid"
    assert ZitadelJwt.peek(token)["iss"] == "i" and ZitadelJwt.looks_like(token)
    assert not ZitadelJwt.looks_like("abc")
    assert code_of(lambda: ZitadelJwt.peek("abc")) == "token_invalid"


@pytest.mark.parametrize(
    ("claims", "accepted"),
    [
        ({"iss": "i", "aud": "a"}, True),
        ({"iss": "i", "aud": ["x", "a"]}, True),
        ({"iss": "i", "aud": "a/"}, False),
        ({"iss": "i/", "aud": "a"}, False),
        ({"iss": "i"}, False),
    ],
)
def test_MatchesTheIssuerAndTheAudienceExactly(claims: dict, accepted: bool) -> None:
    key = _signer("ES256")
    token = ZitadelJwt().sign({**claims, "exp": time.time() + 60}, key)
    expected = "" if accepted else "token_invalid"
    assert _refusal(token, key, issuer="i", audiences=["a"]) == expected


def test_SignerRefusesWrongAlgorithm() -> None:
    pem = ed25519.Ed25519PrivateKey.generate().private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.PKCS8,
        serialization.NoEncryption(),
    )
    with pytest.raises(ZitadelAuthError):
        ZitadelPemSigner(pem.decode(), algorithm="RS256")


def test_KeyFileSigner() -> None:
    pem = rsa.generate_private_key(65537, 2048).private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.TraditionalOpenSSL,
        serialization.NoEncryption(),
    )
    content = json.dumps({"keyId": "7", "userId": "u", "key": pem.decode()})
    signer = ZitadelKeyFileSigner(content)
    assert signer.public_key().key_id == "7"
    assert signer.subject == "u"


@pytest.mark.parametrize("content", ["{}", "no json", "null", '{"key":"k","keyId":"1"}'])
def test_KeyFileSigner_refuses(content: str) -> None:
    assert code_of(lambda: ZitadelKeyFileSigner(content)) == "config_invalid"


def test_TheInternalPartsStayOutOfThePublicModule() -> None:
    for name in ("b64url", "from_b64url"):
        assert not hasattr(jose_package, name)


def test_ThumbprintRFC7638Vector() -> None:
    jwk = {
        "kty": "RSA",
        "e": "AQAB",
        "n": "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tS"
        "oc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YG"
        "jQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-"
        "bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw",
    }
    found = ZitadelThumbprint.of(ZitadelPublicKey(jwk, "RS256"))
    assert found == "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs"


def test_CheckTime_refuses_a_token_of_the_future() -> None:
    key = _signer("ES256")
    now = int(time.time())
    jwt = ZitadelJwt()
    assert _refusal(jwt.sign({"exp": now + 2000, "iat": now + 500}, key), key) == "token_invalid"
    assert _refusal(jwt.sign({"exp": now - 10, "iat": now + 10}, key), key) == ""


def test_Claims_reads_an_audience_that_is_text_or_a_list() -> None:
    key = _signer("ES256")
    for aud in ("a", ["b", "a"]):
        token = ZitadelJwt().sign({"aud": aud, "exp": time.time() + 60}, key)
        assert _refusal(token, key, audiences=["a"]) == "", aud


def test_ParseRefusesBadTokens_round_trips_and_refuses_other_text() -> None:
    raw = bytes([251, 255, 254])
    assert b64url(raw) == "-__-"
    assert from_b64url("-__-") == raw
    with pytest.raises(ValueError, match="not base64url"):
        from_b64url("a+b=")


def test_ParseRefusesBadTokens_refuses_an_unterminated_text_at_once() -> None:
    header = b64url('"' + '\\"' * 500_000)
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        ZitadelJwt().verify(f"{header}.e30.c2ln", lambda kid: [])


_BAD_PEM = "-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----"


@pytest.mark.parametrize(
    "make", [ZitadelPemSigner, ZitadelPemDecrypter], ids=["signer", "decrypter"]
)
def test_SignerRefusesWrongAlgorithm_refuses_a_key_that_cannot_be_read(make) -> None:  # type: ignore[no-untyped-def]
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        make(_BAD_PEM)


def test_SignerRefusesWrongAlgorithm_refuses_what_is_not_a_private_key() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelPemSigner("hello")


@pytest.mark.parametrize("algorithm", ["ES256", "ECDH-ES+A256KW"])
def test_SignerRefusesWrongAlgorithm_refuses_a_SEC1_EC_key(algorithm: str) -> None:
    pem = _EC.private_bytes(
        serialization.Encoding.PEM,
        serialization.PrivateFormat.TraditionalOpenSSL,
        serialization.NoEncryption(),
    ).decode()
    make = ZitadelPemSigner if algorithm == "ES256" else ZitadelPemDecrypter
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        make(pem, algorithm=algorithm)


def test_PEMDecrypter_opens_a_JWE_and_refuses_a_foreign_one() -> None:
    decrypter = ZitadelPemDecrypter(pem_of(_RSA))
    assert decrypter.decrypt(_jwe(_JWE["cases"][0])) == "hello"
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        decrypter.decrypt("a.b.c.d.e")


def test_PEMDecrypter_refuses_an_RSA_key_of_fewer_than_2048_bits() -> None:
    with pytest.raises(ZitadelAuthError, match="config_invalid"):
        ZitadelPemSigner(pem_of(_WEAK))


def test_PEMDecrypter_gives_a_signer_and_a_decrypter_with_their_keys_read() -> None:
    assert ZitadelPemSigner(pem_of(_RSA)).public_key().algorithm == "RS256"
    assert ZitadelPemDecrypter(pem_of(_RSA))


def test_SignAndVerifyEveryAlgorithm_signs_with_a_PEM_key_and_shows_only_the_public_key() -> None:
    signer = _signer("ES256")
    assert "d" not in signer.public_key().jwk
    assert _refusal(ZitadelJwt().sign({"exp": time.time() + 60}, signer), signer) == ""


def test_VerifyRefusesNoneAndCritical_refuses_a_changed_token_and_another_key() -> None:
    key = _signer("ES256")
    token = ZitadelJwt().sign({"exp": time.time() + 10}, key)
    head, _, signature = token.split(".")
    changed = f"{head}.{b64url(to_json({'exp': time.time() + 99}))}.{signature}"
    for bad in (changed, "a.b", "!.!.!"):
        assert _refusal(bad, key) == "token_invalid", bad
    assert _refusal(token, _signer("ES256")) == "token_invalid"


def test_VerifyRefusesNoneAndCritical_lists_only_asymmetric_algorithms() -> None:
    names = [one.name for one in STANDARD_ALGORITHMS]
    assert names == ["RS256", "PS256", "ES256", "ES384", "EdDSA"]


class _Anything:
    def __init__(self, name: str) -> None:
        self.name = name

    def verify(self, key: ZitadelPublicKey, data: bytes, signature: bytes) -> bool:
        return True


@pytest.mark.parametrize("name", ["none", "None", "HS256", "hs512"])
def test_VerifyRefusesNoneAndCritical_refuses_a_custom_algorithm_named(name: str) -> None:
    token = f"{b64url(to_json({'alg': name}))}.{b64url(to_json({'exp': time.time() + 60}))}.c2ln"
    jwt = ZitadelJwt(algorithms=[_Anything(name)])
    with pytest.raises(ZitadelAuthError, match="token_invalid"):
        jwt.verify(token, lambda kid: [ZitadelPublicKey({}, name)])


def test_KeyFileSigner_takes_the_client_when_the_user_is_null() -> None:
    content = json.dumps({"keyId": "7", "userId": None, "clientId": "c", "key": pem_of(_RSA)})
    assert ZitadelKeyFileSigner(content).subject == "c"
