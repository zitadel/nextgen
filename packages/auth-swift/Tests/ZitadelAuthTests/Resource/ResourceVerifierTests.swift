import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private let jwks: ZitadelJSON = [
    "keys": [
        [
            "use": "sig",
            "kty": "RSA",
            "kid": "rsa-1",
            "alg": "RS256",
            "n":
                "nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q",
            "e": "AQAB",
        ],
        [
            "use": "sig",
            "kty": "EC",
            "kid": "ec-1",
            "crv": "P-256",
            "alg": "ES256",
            "x": "DB39wf8werXn6Yahl3T5FmjUe6EJwF3y628cx3TqfOM",
            "y": "sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM",
        ],
        [
            "kty": "EC",
            "x": "tXGKNghAtNU_Bo7WnaYnWhtyHK_KNw_vj8oBF2SGsQw",
            "y": "RW4Ty--PcMd2HgXU9a1lLjvlA_DAqizbj5lhxIDFi0A",
            "crv": "P-256",
            "kid": "ec-strict",
            "alg": "ES256",
            "use": "sig",
        ],
        [
            "kty": "RSA",
            "n":
                "xogdEgqp_-mAuiv-uFZIHTyxulbtlF-YwisC7yRliTFR2SbwEWO0YUcBL4H5a7OhLXpbPbMprPirsOUiDC6yLqxyQqS1MktmVImkBFhCASlmcpJ1MlPEnNzlRnmueMIy0qZUSEpEjdpv58ZovnoxXTNdOvL4Xm-jxIgWrL7dFWoEsZPOGbkQy4nMgyeeGJ1k5Ioq7VmCZjXOwuR222V1buat0ZIsVxvJRC5e7lu4ZkFOA1Z8lwi5Aa5WtzZJg0c8nqX79ov3sUruEF10O1xgE9VsA26_WtFYFHdyje_AoHc_Dezga3scUvQndZtzFfArKTImVRF8iEzgVeaynOlllw",
            "e": "AQAB",
            "kid": "rsa-pss",
            "alg": "PS256",
            "use": "sig",
        ],
    ]
]

private let jwtCases: [Vector] = [
    Vector(
        id: "RS256",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg",
            "error": nil,
        ]
    ),
    Vector(
        id: "ES256",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLTEiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.tK695EuLDt43C_WLGFkudOYUlmKdQKeni8w-yZ7hw2l1_sg20c24rQXixoVzfXG-uVF0ZR6uFZs3pV8v5MXLFQ",
            "error": nil,
        ]
    ),
    Vector(
        id: "v4 type JWT",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.MHaHi5OB-pOhWsTM3lJ0t-soiusMvyVDYJWuMnUh_yzRf-5MtVV78DqfvGB4cvsI3CMQqXSPOycXvC0s6LUAk7Ob8DOr1H9VlXxOaTMokRFf46yje4MeTxNRzh9oMfd0cxBnQ-TztDfjRDGxWMdelXNT1LIjJOYW8fDVmWlLUyXehjgeo_HNZ-TEXMtlnDNL9WIvUv_4KH_nnHC55kTtBKjzPm_xUlS_1xSC_Islhp8vQPBe_eCLIRUWPSwZbbGsObxGHufJkRSpPfuVg6GVDVj-UPad4HflxQ55jjCykVlkWXCnksWSQHQ0FeiAhvIQrDn7oQDIGLU9Ti1pli6-Fw",
            "error": nil,
        ]
    ),
    Vector(
        id: "expired",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTI4MDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.mn0vLDaWdEL8naotS4qekD9qADaJcs6KmYV57RMAmLw7BeEFp8vKOHOcgLD-aBalxTmGsEyjiIqZsAHrUrQjo7dyVj1_y6FuvIEOIqqHHAe96N0k_lj7fhKWWMcEJdX5NQYrsEWsigqScQ-0-h4ecLGZrpro2xoVQ9m6tfgxnsUxHS8mDvVnfKreEH58DNKcavoNOIZ3PYYaYZM5nbpRUAthw88iIGe4WXWpyBL0vmrpKFSg40-KSQqquJSfeqY3HNDJEpIqni_1BsBEFnA4EuZjWsG5j4PaCv3A7pwdXmFTYGnB66wFYe_6f6ZJYf93H9tf__fQgmwgS69_6HlNug",
            "error": "token_expired",
        ]
    ),
    Vector(
        id: "not yet valid",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibmJmIjoxODAwMDAzNjAwLCJzdWIiOiJhZGEifQ.Gc235ZhxkDAE9x2YtudtROajqx-OxV5Jl7ASWRsU2h-utEdCyBguMtl7wFuPxf4z5UauPRBhFsaOAfu3D38YtFaAZ0njI0j61uq_PC6f5_E1a8laeYAXsnZZHdufgRVMFeBZyUDfzGKg4P07oiXKGgFcUM5fe93EISrJZ1W-IhVJNMEoYs-GL7vX4Bh6BClifL8Ur9_syB8pan4LqAcbkL4HgZ4LWXKpBy_W3o-NwtKmqfJtnbGRNnOrXKiX2gEnR2823ForaEzlDEOISgMM-G0nqWREherhglREr9rf6D2jx0DiXcxIXKZ4Y0v-p0JOWaiQE8jLDJaW8B85_u66qQ",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "changed claims",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiZXZlIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "wrong key",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.RoPTK5Fc_tjRyB3S1vJtKbqC4DYQNelZqjcs5fCwMVmfwykXOBQw406BZmGQgHFWKeuRJGycwV3PjoiCzL5myGmuNtfHuudN-hvNRflrtHbFgHbF0hPSBj2oFZM7hwQnsQYNaWhhKIQgvAZEQErKDXcHSydEapzp5Pa-ArnmQ_LBLezoxVVxqVI_jr22Gt666v489H9P4wpZZ_NtjbSmMmJL9t0vPLhmPArQeQTOJX4kZ49XRgcdTxx2kRQweBzfC6FFQ7knLGzcgIw73J9JmzuKxzpS_AQD75Oh-FG0khQzA2cmBUxFnFNqD-RzvrUfXlmw5_GhwGZnieAxo6lJdA",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "wrong issuer",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dR4KE7nRf_88Rw9K_FyRr_v0Tq07kZ-hlT9F8cYcT0dvDTJUK7MIomz1YImQHsq1KiDzm7AzOK1kq6yKDUpZrNMChxoMyF3XVarCu0t3owYzoREug94BDw_s1udPPalmXwG9MzDuuSbkyd-TS-KlYa8wP8DPOiOcvvxkqbK8hvkh6cT-p2Qv4n0cPIl8I-U3k9NP1MrFDK4OsXHQtxfb8XEjBI3cprs1c5-4OeJKjAbv_lx49LBQibesRBCDbaogQWSNzlhr79dP17i7KvY6s0GnEIXshpzwtd0lnBVgv3wISPSLUfsLKaBim4O0UlTGeBybj1u14DBA3SPw2Sx7Cg",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "wrong audience",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJodHRwczovL290aGVyLmV4YW1wbGUuY29tIiwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ZI4_56ZwlmiTgBdAWi778Y9uWZkRO7BOIO2sf_UE0ln_PhAOf5vpts4VnqqB8oVKPgF4wZjjEElQzW_TiOFj47VVAVMw_OAXYfRkqXGh6pnfBWD9h3bm2X4LaR8-Fy-n8-9yN5f-RI7D73cu5Ji8X6yPO2fRnE9SEJEz7t7y6kKHfdy2IToSbjFswx9okZBE1t7z5UZ0GHWib-7esvGUb5onENIoHkmXXBZ4raK2xgH4olzf0YiBbHMsAQLdtsYjYRbs55tmoiF7TB0YAViH7RP1oF_EnoKkhah7v9gORapLnujIhjRHzNsqA0AmIvYmGWfxYDaKgNipud33BDBZdg",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "ID token",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibm9uY2UiOiJuIiwic3ViIjoiYWRhIn0.FQawvjFLXzVt8smtuzDYN_2inY_iF2BdsefqC9JhDCpW_9BuAu8gM_4oe_Hy0zeU_IfhfyfStbLbEoBuLAyxriOzOd0_tfTkRJPJrg_8nPw_IurIdkFlnZ3heohQhGQArLaa5zV2LxPUtk197u4FGZr7FHSHVSkzgxPaGWXAC2ydJgWfu8nPe-TnTOLjJeKqQJaFxBNVl_QakIUwJeDQLZcsxMJzZ1P3DQ5-oA7tsi2q2JoAw87TnLkB728uk7PsfIvDLFPcBVotAtsuKdCTKYl_VdJ8JyzsQaq0qT57XjMMLcEwjSU4gIiwbM0WLBPIYhbuxJJqh4koDkWh4K-ytQ",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "logout token",
        value: [
            "token":
                "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.JbxWkjk2GVvhaUCTN9-Q_wHaL8zlUsllTxLVmwy4f6EAVKwVCXfa9cVvMFDItEX7hwCrTGKNd9cvyA4T0lP0KU1TZ6lufFmm9W6DfYsVYjCfqx0JJCQaBvEG9hyuPPQ5NrPoyaDPmr2FupZB5J4SyJ-YH6_LvAuGXawh0iKPoCGa_BtPm43MAt0_P5P7InlHvfzMrMSIN7JU5uK9feKGOQeOP5mBYFZ1uzaKh0Fu-NBgoPErNRotoUiFa-xacGy_OlzKwgCUmvLKZm5Rz9bEcebfKrw0oa4Ahlj7oQ09vW1qxfKCrp1HqiDgMOwvDcuAu13bQcjo2jPaR6N1Zea-RQ",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "no algorithm",
        value: [
            "token":
                "eyJhbGciOiJub25lIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "public key as HMAC secret",
        value: [
            "token":
                "eyJhbGciOiJIUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ffSXO6NGN1XBd5Cs8c4fmehcjLOrmtrUrV-JsGek-N4",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "not a token",
        value: [
            "token": "abc",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "strict baseline",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.nTbk9OOnYJ0jvnurSd3BYrRGI61N-sP8nogFGkOI8KGjooSMLnDOKPlHmrS1OFIQQliKSk2Do9wK5GfVMyuSSQ",
            "error": nil,
        ]
    ),
    Vector(
        id: "crit that is null",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCIsImNyaXQiOm51bGx9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0._7Y4Zpe8JQPZ4Ua6XYroX3u46ErH-dpTsSyaDpXXwgemo7HIASzjy7ste7IETnad_nU4qcdv9oD-4gE6pIn9ow",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "alg in upper case",
        value: [
            "token":
                "eyJraWQiOiJlYy1zdHJpY3QiLCJ0eXAiOiJhdCtqd3QiLCJBTEciOiJFUzI1NiJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.YjKLn4WZ9D8GTr7xCWthDsOvtHkW4shrOHDVLyiWN84I_bUc6RvTqOD_mHkTFEkHwMctjWSp_zu75mTZ7buGHQ",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "padded signature",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hWsYmI6d-aUwV_wSQKSTNWtAyFVNggwuDljhf3FEh_kvrIYv336xi5NfYcs_bSJYJUjV2zH-O2k1zb-hEe4wZg==",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "line break in the signature",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hgQutUrKo8DjL3ZmUmYrtm1A5vrfjm6X2N8uKGZVZE4l3WFnftLBihjjbz__whzumVl5HJOPdtA9HeM_ix\n1DzQ",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "unused bits set in the signature",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.IZDec89YGD9efmUXcDGW42Yq11DJT8IrTBPeseWNvpOfsUZSqdlAPzmZBuOtUwYts3i7RhneSM6O7C83X19wzh",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "nbf that is a string",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoiMSJ9.ai_Mp53Vp0dKbk3J-svsXbPkANhlzycjKaOP590ccefczk0LnUw1e4AtpO5HL-fcV-N3mhk8K-kRt2gtQNOHTg",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "iat that is a string",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOiIxIiwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.Y8v0SgabviJGbwrT8L2o77Fk2frM26G4TMMjsudvOisagCJRshvfOx05-VF1oqnAZsvghvsH4Z0MbQwoL67IGQ",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "four parts",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.9GIx-ICZJ8PZNoUtQ4ClkHauDu08fXcE8uR1WS4FgY8QtSX1-FloEKzkJkt8OotEr_cEY4jlXZg6rlJgNLNVgw.AAAA",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "nbf that is null",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjpudWxsfQ.zt24t0awf7F7X248ABsg-RRnGo4iNUyVjo4FwgYimkEwny_tApvTXLzzWb5Gbd3t3H4N66yepjX7ZhMFrdeW8Q",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "PS256",
        value: [
            "token":
                "eyJhbGciOiJQUzI1NiIsImtpZCI6InJzYS1wc3MiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.i8akhCCTddl1ifs9SQUK_nIvtMOFn0LlBip1ekHBA-ukf8c0S1PSRQnN8aVxzBBywcgniYJnMfpOUkmfyxtJvVGGl9tZc8_qzPr275h9BYs9DL9zQhoJowRzIWTcYrQjvXxuW9813TPYcN2jeSfHB4L5hO-B1AoIkThf6lDekwKD6FimoUxXGlS2NkHhIJrEIak9-UOfSqPMtr-1MDHHJFxlkn-Qjnx3h4C0tyGUPVy4PwzL5MSkp19K7PT2sTEQqdgXVmMP52Z_a30sklQ_OGV60X5Wjh29vms7XZaXh2MDYdOkFZIYd6ATIU9YrWS1d-xYIrxcgdFqPnTmKVECfQ",
            "error": nil,
        ]
    ),
    Vector(
        id: "exp that is too large",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxZSszMDAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.91Ns8FrXv02ExlWq6jzseuDzrQ6dmgQU3uNnIJC3YRqQ2bfsSP0jOKjXb-_dmyyX3jj4in3cyZXw0lBlQLnRtw",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "nbf that is too large",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoxMDAwMDAwMDAwMDAwMDAwMDAwMH0.YI1pswdm4FW0eXmFs7FsiNl95QKGpm5Ysmq5tFVAPgpsaZU4-kmvP77ZPSoIUnk-np89HquKtnW5VeeDZOCzgw",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "byte order mark before the claims",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.77u_eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.HHctSmqGc7HX3JbE_hzanaFmpLoA8viY9v7oGWj1ULVJb1CksXDTk1Ph7cgRdy2EuoGHqQiWg_tUvH_fuhTyNA",
            "error": "token_invalid",
        ]
    ),
    Vector(
        id: "claims that are not UTF-8",
        value: [
            "token":
                "eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwieCI6Iv8ifQ.Npk5xOu3W7LwfY1KgdoGxwiR-cmlnaCo_XgJwMJDAmAj9I3wvAJVGMDbacZDEx9elWAiYrGUxdUwOhWzNqXwsA",
            "error": "token_invalid",
        ]
    ),
]

@Test private func JWTVectors() async throws {
    let clock = clockAt(ZitadelJSON(1800000000))
    let set = ZitadelKeySet(
        url: "https://zitadel.example.com/keys",
        services: ZitadelServices(http: always(200, jwks), clock: clock))
    let verifier = ZitadelLocalVerifier(
        keys: { { try await set.keys($0) } }, dialect: ZitadelV4Dialect(), clock: clock)
    let want = ZitadelExpectation(
        issuer: try ZitadelIssuer("https://zitadel.example.com"),
        audiences: [try ZitadelAudience("https://api.example.com")])
    for one in jwtCases {
        let code = await errorCode {
            _ = try await verifier.verify(try ZitadelAccessToken(one["token"]!.string!), expecting: want)
        }
        #expect(code == one["error"]?.string, "\(one.id)")
    }
}

@Test private func VerifiesAnEdDsaTokenWithTheKeyOfTheServer() async throws {
    let clock = clockAt(ZitadelJSON(1800000000))
    let seed = Data((0..<32).map { _ in UInt8.random(in: 0...255) })
    let der = Data([48, 46, 2, 1, 0, 48, 5, 6, 3, 43, 101, 112, 4, 34, 4, 32]) + seed
    let pem = "-----BEGIN PRIVATE KEY-----\n\(der.base64EncodedString())\n-----END PRIVATE KEY-----"
    let signer = try ZitadelPemSigner(pem: pem, algorithm: "EdDSA")
    var jwk = try signer.publicKey().jwk
    jwk["alg"] = nil
    let keys = ZitadelJSON.object(ZitadelJSONObject([("keys", .array([.object(jwk)]))]))
    let set = ZitadelKeySet(
        url: "https://zitadel.example.com/keys",
        services: ZitadelServices(http: always(200, keys), clock: clock))
    let verifier = ZitadelLocalVerifier(
        keys: { { try await set.keys($0) } }, dialect: ZitadelV5Dialect(), clock: clock)
    let token = try await ZitadelJwt(clock: clock).sign(
        [
            "iss": "https://zitadel.example.com", "aud": "https://api.example.com", "sub": "ada",
            "exp": ZitadelJSON(1800000600),
        ], signer: signer)
    let want = ZitadelExpectation(
        issuer: try ZitadelIssuer("https://zitadel.example.com"),
        audiences: [try ZitadelAudience("https://api.example.com")])
    let code = await errorCode {
        _ = try await verifier.verify(try ZitadelAccessToken(token), expecting: want)
    }
    #expect(code == nil)
}

private func refusedByTheServer(_ extra: ZitadelJSONObject, without: [String] = []) async throws -> String? {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
    var claims = ZitadelJSONObject([
        ("active", true), ("iss", .string(issuer.issuer)), ("aud", .string(issuer.clientId)), ("sub", "u"),
        ("exp", ZitadelJSON(Int(issuer.clock.now().timeIntervalSince1970) + 600)),
    ])
    for (name, value) in extra { claims[name] = value }
    for name in without { claims[name] = nil }
    let body = Data(ZitadelJSON.object(claims).text().utf8)
    issuer.answer("/introspect") { ZitadelHttpResponse(status: 200, body: body) }
    let want = ZitadelExpectation(
        issuer: try ZitadelIssuer(issuer.issuer), audiences: [try ZitadelAudience(issuer.clientId)])
    return await errorCode {
        _ = try await ZitadelRemoteVerifier(auth.tokenClient, services: issuer.services)
            .verify(try ZitadelAccessToken("opaque"), expecting: want)
    }
}

@Suite private struct IntrospectionNeedsExpiryIssuerAndStart {
    @Test func refusesATokenWithoutExp() async throws {
        #expect(try await refusedByTheServer(ZitadelJSONObject(), without: ["exp"]) == "token_invalid")
    }

    @Test func refusesATokenThatIsNotValidYet() async throws {
        let later = ZitadelJSONObject([("nbf", ZitadelJSON(4_000_000_000))])
        #expect(try await refusedByTheServer(later) == "token_invalid")
    }

    @Test func refusesARefreshTokenThatIntrospectionCallsActive() async throws {
        let refresh = ZitadelJSONObject([("token_type", "refresh_token")])
        #expect(try await refusedByTheServer(refresh) == "token_invalid")
    }

    @Test func refusesATokenWithoutAnIssuer() async throws {
        #expect(try await refusedByTheServer(ZitadelJSONObject(), without: ["iss"]) == "token_invalid")
    }
}

@Suite private struct IntrospectionRefusesInactive {
    @Test func keepsAPositiveAnswerForTheGivenTime() async throws {
        let issuer = ZitadelFakeIssuer()
        let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
        let body = Data(
            ZitadelJSON.object(
                ZitadelJSONObject([
                    ("active", true), ("iss", .string(issuer.issuer)), ("aud", ZitadelJSON([issuer.clientId])),
                    ("sub", "u"), ("amr", ZitadelJSON(["pwd"])),
                    ("exp", ZitadelJSON(Int(issuer.clock.now().timeIntervalSince1970) + 600)),
                ])
            ).text().utf8)
        issuer.answer("/introspect") { ZitadelHttpResponse(status: 200, body: body) }
        let verifier = ZitadelRemoteVerifier(auth.tokenClient, services: issuer.services, cacheForSeconds: 30)
        let want = ZitadelExpectation(
            issuer: try ZitadelIssuer(issuer.issuer), audiences: [try ZitadelAudience(issuer.clientId)])
        _ = try await verifier.verify(try ZitadelAccessToken("opaque"), expecting: want)
        _ = try await verifier.verify(try ZitadelAccessToken("opaque"), expecting: want)
        #expect(issuer.requests.filter { $0.url.path == "/introspect" }.count == 1)
    }

    @Test func refusesAnInactiveToken() async throws {
        let inactive = ZitadelJSONObject([("active", false)])
        #expect(try await refusedByTheServer(inactive) == "token_invalid")
    }

    @Test func refusesAnOpaqueTokenWhenTheResourceExpectsAType() async throws {
        let issuer = ZitadelFakeIssuer()
        let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
        issuer.answer("/introspect") { ZitadelHttpResponse(status: 200, body: Data(#"{"active":true}"#.utf8)) }
        let want = ZitadelExpectation(
            issuer: try ZitadelIssuer(issuer.issuer), audiences: [try ZitadelAudience(issuer.clientId)],
            tokenType: "at+jwt")
        let code = await errorCode {
            _ = try await ZitadelRemoteVerifier(auth.tokenClient, services: issuer.services)
                .verify(try ZitadelAccessToken("opaque"), expecting: want)
        }
        #expect(code == "token_invalid")
        #expect(issuer.requests.filter { $0.url.path == "/introspect" }.isEmpty)
    }
}
