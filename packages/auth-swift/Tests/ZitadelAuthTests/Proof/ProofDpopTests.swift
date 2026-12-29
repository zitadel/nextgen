import Crypto
import Foundation
import Testing
import ZitadelAuthTestKit
import _CryptoExtras

@testable import ZitadelAuth

private let dpopKey = Curve25519.Signing.PrivateKey()
private let dpopX = Base64URL.encode(dpopKey.publicKey.rawRepresentation)
private let dpopThumbprint = Base64URL.encode(
    Data(SHA256.hash(data: Data("{\"crv\":\"Ed25519\",\"kty\":\"OKP\",\"x\":\"\(dpopX)\"}".utf8))))
private let dpopToken = "at-1.example.token"
private let dpopAth = "SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0"

/// The header with the keys of this run, and the claims.
private func unsigned(_ header: String, _ claims: String) -> String {
    let written =
        header
        .replacingOccurrences(of: "$x", with: dpopX)
        .replacingOccurrences(of: "$d", with: Base64URL.encode(dpopKey.rawRepresentation))
        .replacingOccurrences(of: "$k", with: Base64URL.encode(Data(UUID().uuidString.utf8)))
    return "\(Base64URL.encode(Data(written.utf8))).\(claims)"
}

private func signed(_ content: String, by key: Curve25519.Signing.PrivateKey = dpopKey) -> String {
    let signature = try! key.signature(for: Data(content.utf8))
    return "\(content).\(Base64URL.encode(signature))"
}

/// The EdDSA key of the vectors.
private func vectorSigner() throws -> ZitadelPemSigner {
    // PKCS #8 of an Ed25519 key (RFC 8410).
    let der = Data([48, 46, 2, 1, 0, 48, 5, 6, 3, 43, 101, 112, 4, 34, 4, 32]) + dpopKey.rawRepresentation
    return try ZitadelPemSigner(
        pem: "-----BEGIN PRIVATE KEY-----\n\(der.base64EncodedString())\n-----END PRIVATE KEY-----", algorithm: "EdDSA")
}

private let start = 1_700_000_000.0

private func frozen(_ seconds: Double = start) -> ZitadelFixedClock {
    ZitadelFixedClock(Date(timeIntervalSince1970: seconds))
}

private func checker(
    _ clock: any ZitadelClock = ZitadelSystemClock(), algorithms: [String]? = nil, allowBearer: Bool = false,
    nonce: ZitadelSealer? = nil, maxProofsPerUser: Int? = nil
) throws -> ZitadelDPoPChecker {
    let replay = ZitadelReplayGuard(try ZitadelMemoryCache(clock: clock))
    guard let algorithms else {
        return try ZitadelDPoPChecker(
            replay: replay, nonce: nonce, allowBearer: allowBearer, maxProofsPerUser: maxProofsPerUser, clock: clock)
    }
    return try ZitadelDPoPChecker(replay: replay, algorithms: algorithms, allowBearer: allowBearer, clock: clock)
}

private func boundTo(_ jkt: String) -> ZitadelClaims {
    var claims = ZitadelJSONObject()
    if !jkt.isEmpty { claims["cnf"] = ["jkt": .string(jkt)] }
    return claims
}

private func bound() throws -> ZitadelClaims { boundTo(dpopThumbprint) }

/// A fresh request with a valid proof of the key of the vectors.
private func proven(_ clock: any ZitadelClock = ZitadelSystemClock(), nonce: String? = nil) async throws
    -> ZitadelHttpRequest
{
    try await ZitadelDPoPSender(vectorSigner(), clock: clock).prove(
        ZitadelHttpRequest(url: "https://api.example.com/orders"), token: try ZitadelAccessToken("at"), nonce: nonce)
}

private func refusal(_ checker: ZitadelDPoPChecker, _ request: ZitadelHttpRequest, _ claims: ZitadelClaims) async
    -> ZitadelAuthError?
{
    do {
        _ = try await checker.check(request, claims: claims)
        Issue.record("accepted")
        return nil
    } catch {
        let known = error as? ZitadelAuthError
        #expect(known != nil)
        return known
    }
}

private func part(_ proof: String?, _ index: Int) throws -> ZitadelJSON {
    let parts = try #require(proof).split(separator: ".")
    return try ZitadelJSON.parse(try #require(Base64URL.decode(String(parts[index]))))
}

private func target(_ address: String) async throws -> String? {
    let out = try await ZitadelDPoPSender(vectorSigner()).prove(
        ZitadelHttpRequest(url: address), token: nil, nonce: nil)
    return try part(out.headers["dpop"], 1)["htu"]?.string
}

private let dpopCases: [Vector] = [
    Vector(
        id: "a valid proof",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "ok",
        ]
    ),
    Vector(
        id: "an ES256 proof",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": "m-TMNIgoJKPdmD_emc8_MI0w6-XG02GMSLu193zVNLE",
            "proof": #"""
            eyJhbGciOiJFUzI1NiIsImp3ayI6eyJrdHkiOiJFQyIsImNydiI6IlAtMjU2IiwieCI6IkRWMWpNck12T0wySHktQ3lnWWJRMjlXTmFYVDVRSkZZVWVKYTVwZEJiZ0UiLCJ5IjoiWDg1dmZJWVFua2xuWmNTUGE4d0RGMFdaSWJLcW5UQTk2T1RIUm5FNTYySSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.A67jmgURU2Xqgt-14tyGt7OwJmOm5t8iZ2NDmUqj-75cRTavnxnRl8O6luuKWW4eoSHCZrLKUsVSpDRRvTKM1g
            """#,
            "result": "ok",
        ]
    ),
    Vector(
        id: "iat at the start of the window",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5NzAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "ok",
        ]
    ),
    Vector(
        id: "iat at the end of the window",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "ok",
        ]
    ),
    Vector(
        id: "iat too old",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5Njk5LCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "iat too far ahead",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAxLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "no iat",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwianRpIjoiaWQtMSJ9"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "iat is text",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoiMTcwMDAwMDAwMCIsImp0aSI6ImlkLTEifQ"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "no jti",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwfQ"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "another method",
        value: [
            "now": 1700000000,
            "method": "DELETE",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "htm in lower case",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiZ2V0IiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "another path",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/other",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "another host",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9ldmlsLmV4YW1wbGUuY29tL29yZGVycyIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "another scheme",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cDovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "htu with user info",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hQGFwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "htu with query, fragment, default port and capitals",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiSFRUUFM6Ly9BUEkuZXhhbXBsZS5jb206NDQzL29yZGVycz94PTEjeSIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9"
                    ))),
            "result": "ok",
        ]
    ),
    Vector(
        id: "the query of the request is ignored",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders?page=2",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "ok",
        ]
    ),
    Vector(
        id: "an escaped slash is not a slash",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/a/b",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vYSUyRmIiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "an unreserved character can be escaped",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vJTZGcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ"
                    ))),
            "result": "ok",
        ]
    ),
    Vector(
        id: "no ath",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJodG0iOiJHRVQiLCJodHUiOiJodHRwczovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "the ath of another token",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiIyU21LRU5Hd2MxZzMzRXZZWGF4a0d3ODg3eWVrZmwxVHBVOHZQMXN2el9vIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "another token with this proof",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "stolen",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "a key that the token is not bound to",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6IlBXSkZ6VElBOTBlRlB2WGRXaVZOUlYwMkkwMnU3aUxCcjhiVUNNYUQ3dTgifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.akEBURLfBUKhbgCfGoso_90ee9oV1nrQnQbnVC6VOmnZA91UQozMrOB5BEJys9tZFbngEtWgzVqdUlwSYYGTCw
            """#,
            "result": "invalid_token",
        ]
    ),
    Vector(
        id: "a token that is bound to no key",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": "",
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_token",
        ]
    ),
    Vector(
        id: "signed by another key than the jwk",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ), by: Curve25519.Signing.PrivateKey())),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "typ JWT",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"JWT"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "no typ",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"}}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "no jwk",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": #"""
            eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0In0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.hccYNd4wvs7Tsrkutpjt_QoSY4OkAJE28on3cSzMmf_M1kEoTriG1-jIFsTFLZwJQy6qF30sWA8LXbAGOo_VCw
            """#,
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "a jwk with the private key",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x","d":"$d"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "a critical header",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","crit":["exp"],"jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "alg none",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                unsigned(
                    #"{"alg":"none","typ":"dpop+jwt","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"}}"#,
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                ) + "."),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "alg HS256",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                unsigned(
                    #"{"alg":"HS256","typ":"dpop+jwt","jwk":{"kty":"oct","k":"$k"}}"#,
                    "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0"
                ) + ".c2ln"),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "not a JWT",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": #"""
            abc
            """#,
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "too long",
        value: [
            "now": 1700000000,
            "method": "GET",
            "url": "https://api.example.com/orders",
            "token": "at-1.example.token",
            "jkt": ZitadelJSON(dpopThumbprint),
            "proof": ZitadelJSON(
                signed(
                    unsigned(
                        #"{"alg":"EdDSA","jwk":{"kty":"OKP","crv":"Ed25519","x":"$x"},"typ":"dpop+jwt"}"#,
                        "eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYSJ9"
                    ))),
            "result": "invalid_dpop_proof",
        ]
    ),
    Vector(
        id: "RFC 9449 §7.1, call with a token",
        value: [
            "now": 1562262618,
            "method": "GET",
            "url": "https://resource.example.org/protectedresource",
            "token": "Kz~8mXK1EalYznwH-LC-1fBAo.4Ljp~zsPE_NeO.gxU",
            "jkt": "0ZcOCORZNYy-DWpqq30jZyJGHTN0d2HglBV3uiguA4I",
            "proof": #"""
            eyJ0eXAiOiJkcG9wK2p3dCIsImFsZyI6IkVTMjU2IiwiandrIjp7Imt0eSI6IkVDIiwieCI6Imw4dEZyaHgtMzR0VjNoUklDUkRZOXpDa0RscEJoRjQyVVFVZldWQVdCRnMiLCJ5IjoiOVZFNGpmX09rX282NHpiVFRsY3VOSmFqSG10NnY5VERWclUwQ2R2R1JEQSIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJlMWozVl9iS2ljOC1MQUVCIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9yZXNvdXJjZS5leGFtcGxlLm9yZy9wcm90ZWN0ZWRyZXNvdXJjZSIsImlhdCI6MTU2MjI2MjYxOCwiYXRoIjoiZlVIeU8ycjJaM0RaNTNFc05yV0JiMHhXWG9hTnk1OUlpS0NBcWtzbVFFbyJ9.2oW9RP35yRqzhrtNP86L-Ey71EOptxRimPPToA1plemAgR6pxHF8y6-yqyVnmcw6Fy1dqd-jfxSYoMxhAJpLjA
            """#,
            "result": "ok",
        ]
    ),
    Vector(
        id: "oauth4webapi 3.8.9 ES256",
        value: [
            "now": 1797918984,
            "method": "POST",
            "url": "https://api.example.com/mcp",
            "token": "at-1.example.token",
            "jkt": "YVNDZbdRmOtjacnTBydkO41dAfJzpHR-5eVY3XNSdhI",
            "proof": #"""
            eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjhSOGZhNHRXZ3pRcUo4YUdfclZpdk5MS3hDeGtNVV9kV0YtY0J1ODhrRVEiLCJ5IjoiUksxSi15S21yX3czN0FKZG5nY0wwUkpYS19GVFk0b0Q4WTVFek8tS2h6ayIsImNydiI6IlAtMjU2In19.eyJpYXQiOjE3OTc5MTg5ODQsImp0aSI6IjFMNV95bXZzNTl5dlVTbnNSTXBVNlZkSHpzQlU3S2Y5RS13TmZ4dTlVQUUiLCJodG0iOiJQT1NUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vbWNwIiwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.SOUYgv1o6Ujww5Hd6aJBYywRiRAzt5NYUNoGiRH8k8n2m1I5-pAhnIdl_PeFB5yKnKym1_UsSHaCH6irOD0K1A
            """#,
            "result": "ok",
        ]
    ),
    Vector(
        id: "@modelcontextprotocol/client 2.6.0 ES256",
        value: [
            "now": 1797918984,
            "method": "POST",
            "url": "https://api.example.com/mcp",
            "token": "at-1.example.token",
            "jkt": "MWL0J8RlOxFRf7bzIAxFyvCtPSMaIjrry_yEGs3E2vU",
            "proof": #"""
            eyJhbGciOiJFUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6IkVDIiwieCI6IjJDUExIM2NVanZKd0ttbFRjc2YyZ2tqcS1WcXo5VkRpZlJkM2ZxYjhhR2siLCJ5IjoiY05Ta1NLbGdMRHJkWno4eFo5T2RkVmFlRWlLV3NYQ0Z1NHdMRjRRajQ1ZyIsImNydiI6IlAtMjU2In19.eyJqdGkiOiJrRTVUX1ZlUVg2Q1c4RVA5b3hPcjhBIiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.g8uILIDnr_hVnGwsHSW5aeYNrK3bSKbucy2hyUk_q20HvBn6K0i23qU6cjYHw8mMyALDznv10ncFzxaMpsUH7Q
            """#,
            "result": "ok",
        ]
    ),
    Vector(
        id: "@modelcontextprotocol/client 2.6.0 EdDSA",
        value: [
            "now": 1797918984,
            "method": "POST",
            "url": "https://api.example.com/mcp",
            "token": "at-1.example.token",
            "jkt": "KlX80rnSzkUUA_d-3Zs4Zwerz4dt1PMl2lkZ5YiQ1cI",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Ik9LUCIsImNydiI6IkVkMjU1MTkiLCJ4IjoicnBGcHllQ3QybFpHQUZyOEdLYWJKLUNBVmZpUEpMajNOdjd0OFhDNXZGcyJ9fQ.eyJqdGkiOiJkTmtJVTBrLTNFTEgzSHFyWUMtTVp3IiwiaHRtIjoiUE9TVCIsImh0dSI6Imh0dHBzOi8vYXBpLmV4YW1wbGUuY29tL21jcCIsImlhdCI6MTc5NzkxODk4NCwiYXRoIjoiU1dQQ3VpT19MbGExWmZoeTBSSDg3TEp6dWVPQVB2T0RVeHBja2hsX2tsMCJ9.0feNVp-ltyzK5gijfgN9OoUCQd3Gnkz_2ksUP78g0XCm8HrB3Uxa8r4GkiTMzESz0xLkJA893i7OTJLupPEyDQ
            """#,
            "result": "ok",
        ]
    ),
]

@Test(arguments: dpopCases)
private func GivesResultForName(_ one: Vector) async throws {
    let check = try checker(clockAt(one["now"]))
    var head = ZitadelHeaders()
    head.set("authorization", "DPoP \(try #require(one["token"]?.string))")
    head.set("dpop", try #require(one["proof"]?.string))
    let request = ZitadelHttpRequest(
        method: try #require(one["method"]?.string), url: try #require(one["url"]?.string), headers: head)
    var result = "ok"
    do {
        _ = try await check.check(request, claims: boundTo(try #require(one["jkt"]?.string)))
    } catch let error as ZitadelAuthError {
        result = error.serverError ?? error.code.rawValue
    }
    #expect(result == one["result"]?.string)
}

@Suite private struct DPoPSender {
    @Test func namesItsKeyAndAlgorithm() throws {
        let sender = try ZitadelDPoPSender(vectorSigner(), clock: frozen())
        #expect(try sender.thumbprint() == dpopThumbprint)
        #expect(sender.algorithm == "EdDSA")
    }

    @Test func signsTheMethodTheAddressTheTokenAndTheNonce() async throws {
        let sender = try ZitadelDPoPSender(vectorSigner(), clock: frozen())
        let request = ZitadelHttpRequest(method: "POST", url: "https://API.example.com:443/orders?page=1#x")
        let out = try await sender.prove(request, token: try ZitadelAccessToken(dpopToken), nonce: "n-1")
        #expect(request.headers["dpop"] == nil)
        #expect(out.headers["authorization"] == "DPoP \(dpopToken)")
        let header = try part(out.headers["dpop"], 0)
        #expect(header["typ"]?.string == "dpop+jwt")
        #expect(header["jwk"]?["kty"]?.string == "OKP")
        #expect(header["jwk"]?["d"] == nil)
        let claims = try part(out.headers["dpop"], 1)
        #expect(claims["htm"]?.string == "POST")
        #expect(claims["htu"]?.string == "https://api.example.com/orders")
        #expect(claims["iat"]?.int == Int(start))
        #expect(claims["ath"]?.string == dpopAth)
        #expect(claims["nonce"]?.string == "n-1")
        // A token request has no token, and each proof has its own ID.
        let again = try await sender.prove(request, token: nil, nonce: nil)
        let next = try part(again.headers["dpop"], 1)
        #expect(again.headers["authorization"] == nil)
        #expect(next["ath"] == nil)
        #expect(next["nonce"] == nil)
        #expect(next["jti"] != claims["jti"])
    }

    @Test func keepsTheContract() async throws {
        let signer = try vectorSigner()
        for one in zitadelProofSenderContract({ try ZitadelDPoPSender(signer) }) { try await one.run() }
    }
}

private let dpopTargets: [Vector] = [
    Vector(
        id: "https://api.example.com",
        value: ["address": "https://api.example.com", "htu": "https://api.example.com/"]),
    Vector(
        id: "HTTPS://API.Example.com:443/a?b=1#c",
        value: ["address": "HTTPS://API.Example.com:443/a?b=1#c", "htu": "https://api.example.com/a"]),
    Vector(
        id: "http://localhost:80/a",
        value: ["address": "http://localhost:80/a", "htu": "http://localhost/a"]),
    Vector(
        id: "http://localhost:8080/a/",
        value: ["address": "http://localhost:8080/a/", "htu": "http://localhost:8080/a/"]),
    Vector(
        id: "https://api.example.com/a%2Fb/%7e%20x",
        value: ["address": "https://api.example.com/a%2Fb/%7e%20x", "htu": "https://api.example.com/a%2Fb/~%20x"]),
]

private let escapedPaths: [(String, String)] = [
    ("https://a.example/%24%26%2B%3A%3D%40", "https://a.example/$&+:=@"),
    ("https://a.example/!*'();,", "https://a.example/%21%2A%27%28%29%3B%2C"),
    ("https://a.example/%ff%c3%a9", "https://a.example/%FF%C3%A9"),
    ("https://a.example/x/../orders", "https://a.example/orders"),
    ("https://a.example/x/%2E%2e/./orders", "https://a.example/orders"),
    ("https://a.example/a/..", "https://a.example/"),
    ("https://a.example/%-0", "https://a.example/%-0"),
]

@Suite private struct DPoPTargets {
    @Test(arguments: dpopTargets)
    func writesAddressAsHtu(_ one: Vector) async throws {
        #expect(try await target(try #require(one["address"]?.string)) == one["htu"]?.string)
    }

    @Test(arguments: escapedPaths)
    func escapesThePathOfAddressAsTheOtherLibrariesDo(_ address: String, _ htu: String) async throws {
        #expect(try await target(address) == htu)
    }
}

@Test private func DPoPCheckerContract() async throws {
    let claims = try bound()
    for one in zitadelProofCheckerContract({ try checker() }, claims: claims, proven: { try await proven() }) {
        try await one.run()
    }
}

private struct Down: ZitadelCache {
    func get(_ key: String) async throws -> String? { throw URLError(.cannotConnectToHost) }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws { throw URLError(.cannotConnectToHost) }
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool { throw URLError(.cannotConnectToHost) }
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws
        -> ZitadelAddOutcome
    {
        throw URLError(.cannotConnectToHost)
    }
}

@Suite private struct AProofWorksOnce {
    @Test func keepsAProofUsedForAsLongAsItIsFreshAndNoLongerRefusedOnes() async throws {
        let time = frozen()
        // The client is ahead by the whole window, so the proof stays fresh for two.
        let request = try await proven(frozen(start + 300))
        let one = try checker(time)
        var put = request
        put.method = "PUT"
        _ = await refusal(one, put, try bound())
        _ = try await one.check(request, claims: try bound())
        for later in [0.0, 600] {
            time.advance(later)
            let error = await refusal(one, request, try bound())
            #expect(error?.code == .proofRepeated)
            #expect(error?.serverError == "invalid_dpop_proof")
        }
    }

    @Test func failsClosedWithACacheThatFails() async throws {
        let down = try ZitadelDPoPChecker(replay: ZitadelReplayGuard(Down()))
        #expect(await refusal(down, try await proven(), try bound())?.code == .storeUnavailable)
    }
}

private actor Owners: ZitadelCache {
    var seen: [String] = []

    func get(_ key: String) -> String? { nil }

    func put(_ key: String, _ value: String, lifeSeconds: Int) {}

    func addIfAbsent(_ key: String, lifeSeconds: Int) -> Bool { true }

    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) -> ZitadelAddOutcome {
        seen.append(quota.owner)
        return .added
    }
}

@Suite private struct AUserHoldsALimitedNumberOfProofs {
    private func claims(_ subject: String, _ client: String = "web") throws -> ZitadelClaims {
        var claims = try bound()
        claims["sub"] = .string(subject)
        claims["client_id"] = .string(client)
        return claims
    }

    @Test func refusesTheNextProofOfThatUserAndClientOnly() async throws {
        let one = try checker(maxProofsPerUser: 1)
        let used = try await proven()
        _ = try await one.check(used, claims: try claims("alice"))
        let error = await refusal(one, try await proven(), try claims("alice"))
        #expect(error?.code == .proofLimitReached)
        #expect(error?.httpStatus == 429)
        #expect(await refusal(one, used, try claims("alice"))?.code == .proofRepeated)
        _ = try await one.check(try await proven(), claims: try claims("bob"))
        _ = try await one.check(try await proven(), claims: try claims("alice", "cli"))
    }

    @Test func keepsASeparateLimitForEachIssuer() async throws {
        let one = try checker(maxProofsPerUser: 1)
        for user in [try claims("alice"), try bound()] {
            var first = user
            first["iss"] = "https://a.example"
            var other = user
            other["iss"] = "https://b.example"
            _ = try await one.check(try await proven(), claims: first)
            #expect(await refusal(one, try await proven(), first)?.code == .proofLimitReached)
            _ = try await one.check(try await proven(), claims: other)
        }
    }

    @Test func storesOnlyTheHashOfTheOwner() async throws {
        let cache = Owners()
        let one = try ZitadelDPoPChecker(replay: ZitadelReplayGuard(cache))
        var user = try claims("<a>&/é\u{2028}\u{8}\u{1}\"\\", "")
        user["iss"] = "https://a.example/<é>&\""
        _ = try await one.check(try await proven(), claims: user)
        let raw = "[\"sub\",\"https://a.example/<é>&\\\"\",\"<a>&/é\u{2028}\\b\\u0001\\\"\\\\\",\"\"]"
        let encoded = Data(SHA256.hash(data: Data(raw.utf8))).base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
        #expect(await cache.seen == ["zitadel:replay:owner:\(encoded)"])
    }

    @Test func countsTokensWithoutASubjectAgainstTheirKey() async throws {
        let one = try checker(maxProofsPerUser: 1)
        _ = try await one.check(try await proven(), claims: try bound())
        #expect(await refusal(one, try await proven(), try bound())?.code == .proofLimitReached)
        _ = try await one.check(try await proven(), claims: try claims("alice"))
    }

    @Test func doesNotCountARefusedProof() async throws {
        let one = try checker(maxProofsPerUser: 1)
        var put = try await proven()
        put.method = "PUT"
        _ = await refusal(one, put, try claims("alice"))
        _ = try await one.check(try await proven(), claims: try claims("alice"))
    }

    @Test func freesRoomWhenAProofExpires() async throws {
        let time = frozen()
        let one = try checker(time, maxProofsPerUser: 1)
        _ = try await one.check(try await proven(time), claims: try claims("alice"))
        time.advance(301)
        _ = try await one.check(try await proven(time), claims: try claims("alice"))
    }

    @Test func holds5000ProofsByDefault() throws {
        #expect(try checker().maxProofsPerUser == 5000)
        #expect(try checker(maxProofsPerUser: 7).maxProofsPerUser == 7)
    }
}

@Test private func AsksForItsOwnNonceAndRenewsItAfterHalfAWindow() async throws {
    let time = frozen()
    let sealer = try ZitadelSealer([try ZitadelSecret("0123456789abcdef0123456789abcdef")])
    let one = try checker(time, nonce: sealer)
    func ask(_ nonce: String? = nil) async throws -> ZitadelHeaders {
        try await one.check(try await proven(time, nonce: nonce), claims: try bound())
    }
    func refused(_ nonce: String? = nil) async throws -> ZitadelAuthError? {
        await refusal(one, try await proven(time, nonce: nonce), try bound())
    }
    let first = try await refused()
    #expect(first?.serverError == "use_dpop_nonce")
    let fresh = try #require(first?.responseHeaders["dpop-nonce"])
    #expect(sealer.open("dpop-nonce", fresh) == "1700000000")
    #expect(try await ask(fresh)["dpop-nonce"] == nil)
    #expect(try await refused("forged")?.serverError == "use_dpop_nonce")
    time.advance(180)
    #expect(try await ask(fresh)["dpop-nonce"] != nil)
    time.advance(180)
    let expired = try await refused(fresh)
    #expect(expired?.serverError == "use_dpop_nonce")
    #expect(expired?.responseHeaders["dpop-nonce"] != nil)
}

@Suite private struct AProofNeedsOneTokenOfTheDPoPScheme {
    @Test(arguments: ["two proofs", "bearer", "no token", "two tokens"])
    func refuses(_ what: String) async throws {
        var request = try await proven()
        switch what {
        case "two proofs": request.headers.add("dpop", try #require(request.headers["dpop"]))
        case "bearer": request.headers.set("authorization", "Bearer at")
        case "no token": request.headers.remove("authorization")
        default: request.headers.add("authorization", "DPoP at")
        }
        _ = await refusal(try checker(), request, try bound())
    }

    @Test func refusesACnfClaimThatIsNoObject() async throws {
        _ = await refusal(try checker(), try await proven(), ZitadelJSONObject([("cnf", "x")]))
    }

    @Test(arguments: [
        ("Bearer a", SentToken(scheme: "Bearer", token: "a")),
        ("dpop a", SentToken(scheme: "DPoP", token: "a")),
        ("DPoP  a", SentToken(scheme: "DPoP", token: "a")),
        ("Basic a", SentToken(scheme: "")),
        ("DPoP", SentToken(scheme: "DPoP", invalid: true)),
        ("DPoP a, b", SentToken(scheme: "DPoP", invalid: true)),
        ("Basic a, Bearer b", SentToken(scheme: "Bearer", invalid: true)),
    ])
    func readsTheTokenOf(_ authorization: String, _ want: SentToken) {
        let request = ZitadelHttpRequest(url: "https://a.example/", headers: ["authorization": authorization])
        #expect(readToken(request) == want)
    }

    @Test func givesACheckerThePublicAddressAndLeavesTheBodyOfTheRequest() {
        let request = ZitadelHttpRequest(method: "POST", url: "http://10.0.0.1:8080/a%2Fb?c=1", body: Data("x".utf8))
        let seen = publicRequest(request, address: "https://api.example.com/base")
        #expect(seen.url == "https://api.example.com/a%2Fb?c=1")
        #expect(seen.body == request.body)
    }

    @Test func offersBearerOnlyWithoutADPoPChecker() {
        let challenges = bindingChallenges(
            ZitadelChallenge(error: "invalid_token"), scheme: "DPoP", checkers: [])
        #expect(challenges == [ZitadelChallenge(error: "invalid_token")])
    }
}

// The types of Swift leave no way to build a checker without a replay guard, a sender without a signer
// or a nonce check without a sealer.
@Suite private struct DPoPConfiguration {
    @Test(arguments: ["a wide window", "no window", "none", "a shared secret", "no algorithm"])
    func refuses(_ what: String) throws {
        let replay = ZitadelReplayGuard(try ZitadelMemoryCache())
        let window = what == "a wide window" ? 360 : what == "no window" ? 0 : 300
        let algorithms =
            what == "none"
            ? ["none"]
            : what == "a shared secret"
                ? ["HS256"]
                : what == "no algorithm"
                    ? [] : ["ES256"]
        #expect(throws: ZitadelAuthError.self) {
            _ = try ZitadelDPoPChecker(replay: replay, algorithms: algorithms, windowSeconds: window)
        }
    }

    @Test(arguments: [0, -1])
    func refusesALimitOf(_ limit: Int) throws {
        let replay = ZitadelReplayGuard(try ZitadelMemoryCache())
        do {
            _ = try ZitadelDPoPChecker(replay: replay, maxProofsPerUser: limit)
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.field == "maxProofsPerUser")
        }
    }

    @Test func acceptsOnlyItsAlgorithms() async throws {
        let one = try checker(algorithms: ["ES256"], allowBearer: true)
        #expect(one.allowBearer)
        #expect(one.algorithms == ["ES256"])
        #expect(one.bindsKey)
        _ = await refusal(one, try await proven(), try bound())
    }

    @Test(arguments: ["RS256", "ES384"])
    func refusesASenderKeyFor(_ algorithm: String) throws {
        let pem =
            try algorithm == "RS256"
            ? _RSA.Signing.PrivateKey(keySize: .bits2048).pemRepresentation
            : P384.Signing.PrivateKey().pemRepresentation
        let signer = try ZitadelPemSigner(pem: pem, algorithm: algorithm)
        do {
            _ = try ZitadelDPoPSender(signer)
            Issue.record("accepted")
        } catch let error as ZitadelAuthError {
            #expect(error.field == "dpop")
        }
    }
}

private struct OwnChecker: ZitadelSchemeChecker {
    let bindsKey = true
    let algorithms = ["ES256"]
    let allowBearer = false

    func check(_ request: ZitadelHttpRequest, claims: ZitadelClaims) async throws -> ZitadelHeaders {
        ZitadelHeaders()
    }
}

@Test private func aCheckerOfItsOwnIsOneOfTheDPoPScheme() {
    #expect(!allowsBearer([OwnChecker()]))
    let challenges = bindingChallenges(ZitadelChallenge(), scheme: "DPoP", checkers: [OwnChecker()])
    #expect(challenges.map(\.scheme) == ["DPoP"])
}

private let readTokenCases: [(String, SentToken)] = [
    ("Bearer a", SentToken(scheme: "Bearer", token: "a")),
    ("dpop a", SentToken(scheme: "DPoP", token: "a")),
    ("DPoP  a", SentToken(scheme: "DPoP", token: "a")),
    ("Basic a", SentToken(scheme: "")),
    ("DPoP", SentToken(scheme: "DPoP", invalid: true)),
    ("DPoP a, b", SentToken(scheme: "DPoP", invalid: true)),
    ("Basic a, Bearer b", SentToken(scheme: "Bearer", invalid: true)),
]

@Test(arguments: readTokenCases)
private func ReadsTheTokenOf(_ authorization: String, _ want: SentToken) {
    let request = ZitadelHttpRequest(url: "https://a.example/", headers: ["authorization": authorization])
    #expect(readToken(request) == want)
}
