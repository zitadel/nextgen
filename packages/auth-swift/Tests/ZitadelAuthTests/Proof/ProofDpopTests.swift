import Crypto
import Foundation
import Testing
import ZitadelAuthTestKit
import _CryptoExtras

@testable import ZitadelAuth

private let dpopThumbprint = "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU"
private let dpopToken = "at-1.example.token"
private let dpopAth = "SWPCuiO_Lla1Zfhy0RH87LJzueOAPvODUxpckhl_kl0"
private let dpopKeyD = "QjMgbjxheUpropI_Az3s3PypU1P9Wwr8V8FjaGrC0EI"

/// The EdDSA key of the vectors.
private func vectorSigner() throws -> ZitadelPemSigner {
    let d = try #require(Base64URL.decode(dpopKeyD))
    // PKCS #8 of an Ed25519 key (RFC 8410).
    let der = Data([48, 46, 2, 1, 0, 48, 5, 6, 3, 43, 101, 112, 4, 34, 4, 32]) + d
    return try ZitadelPemSigner(
        pem: "-----BEGIN PRIVATE KEY-----\n\(der.base64EncodedString())\n-----END PRIVATE KEY-----", algorithm: "EdDSA")
}

private let start = 1_700_000_000.0

private func frozen(_ seconds: Double = start) -> ZitadelFixedClock {
    ZitadelFixedClock(Date(timeIntervalSince1970: seconds))
}

private func checker(
    _ clock: any ZitadelClock = ZitadelSystemClock(), algorithms: [String]? = nil, allowBearer: Bool = false,
    nonce: ZitadelSealer? = nil
) throws -> ZitadelDPoPChecker {
    let replay = ZitadelReplayGuard(try ZitadelMemoryCache(clock: clock))
    guard let algorithms else {
        return try ZitadelDPoPChecker(replay: replay, nonce: nonce, allowBearer: allowBearer, clock: clock)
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5NzAwLCJqdGkiOiJpZC0xIn0.-x4Z8_72jFjooxUTM7-V87VUjA9QzfsV7q6zPQjhB25r6B40QWjhD-NgSRl7NxCyMbJmfF3-_jZQYXaRPlXNBQ
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAwLCJqdGkiOiJpZC0xIn0.DIUxJ-y80UNom0Hy87avEziWCGkg2cJSD9j73x5HEFoL2WZRy_NCTXYv5cs2U72zeq7OXXCQrdTeLUtPztSXAg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNjk5OTk5Njk5LCJqdGkiOiJpZC0xIn0.FtyecDcJ4pzTXuGtudKDXZZXzZ7lXbxNE5OVVzfHDmMmX1MMhZMGMnUcDdZ5cqiFCRC__R5NzHnKHPI0ruLkBQ
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMzAxLCJqdGkiOiJpZC0xIn0.gs0D6ghvmzm2NV23JT8d7wBv5qCcpSivZ_MtQVN7wJOabXuVYUzlTrT_S7I7JxDz57WHsFo-8N8imwB-eJ_YBQ
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwianRpIjoiaWQtMSJ9.5I0-uvvILCEnjQCIFFJkP1sK_qyw7hSkR5N-Vh7okyPUI--2hTykgos-cExwFSHPIbq24PBFiIxd23ApldNUDA
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoiMTcwMDAwMDAwMCIsImp0aSI6ImlkLTEifQ.npFd5P5DM2ZSnaC9dWQxf-zF6acDbmL-0A0uD3ckDzzUjeKbIgJK60H1Fs2ThmwBipv95E8FqdGCIvfzgpCMBQ
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwfQ._CrZ2QVOhziK0ZXoAlN_DOsHYiP9B4uDbYr_PF_HANwBeKJVO7l6TeBDnd9uz6mCY7qavPprvDoJWzNIQN77Bg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiZ2V0IiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0._Dj_AdJE7tqcPj209HgVvG563pBzjrOehloKqkDDE5W-KaQrhCymhcFNiWjbMkhOY-RYjGinQqPdZ859ijZECQ
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9ldmlsLmV4YW1wbGUuY29tL29yZGVycyIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.ZC7B7UwHhomY6tM8hqjvwrRpbuu5X4Yn47zliI1qGeADMXuIgafEBb3uZQ6VaOUjT4R6IpkzihgJ64p1QBIwBw
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cDovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.vpSG4yunb4HRYNybJfayZZPI0GyLRDmqC7v3tiwQsUI50sBgWBNH_SRIUWMpGQEkeYO8aRHed_7eMdZEDBz6AQ
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hQGFwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.MyA1auvJqx1kraJnKhdFiTbVrU5A3R6K-0SsNMFeil8RSpvtOslATy6h0_b2LjHHsCVnZSj79PMC-dB9cbnRDg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiSFRUUFM6Ly9BUEkuZXhhbXBsZS5jb206NDQzL29yZGVycz94PTEjeSIsImlhdCI6MTcwMDAwMDAwMCwianRpIjoiaWQtMSJ9.cLoEwAX3qAwYCxReEL6WcYDin_xDzIkLtfCTZDLrQxOczLzaaOxbBIXMCmVaG7jPR7i5WJG6Xx08iBXUe-P3Dw
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vYSUyRmIiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ._iGxbjBnwnQzGe6sm0EkeyqlCpm2moVTcHKxG9uJD8nuhqQpCYpCgy1BYwqNrDO3k3_jEJzZiamare0oCrvYBg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vJTZGcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.QirmRoC8GElUOsXTABgzWk-b5qM3f5nO2b9eXwMznR4hrMJrqlfUsq9JKzvBIDHTdc9R3HLWPVFGBndDiqzgBA
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJodG0iOiJHRVQiLCJodHUiOiJodHRwczovL2FwaS5leGFtcGxlLmNvbS9vcmRlcnMiLCJpYXQiOjE3MDAwMDAwMDAsImp0aSI6ImlkLTEifQ.AUj3A8H4aedtkr97ri5B4OsRZX_3lm5ZxfgCvAbAdFDU4URvPpuVAcjmjwMbXbZ9jQ1bkyrbNA0rYLsJzaEyBg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiIyU21LRU5Hd2MxZzMzRXZZWGF4a0d3ODg3eWVrZmwxVHBVOHZQMXN2el9vIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.FU1aNP6vR1ia0Y8avBTxFkLLNa9s85q2YfCU5vjzdLVPCXxisY7reqkzEhEvT5vX82OAg5fCOC5HaPo854cYBw
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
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
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.fxVh7VFvsCP6TCjy5WKqP9pOH88UW9kxylCjqXPo39JXDxRbbhMc-Lx0N1KBuiTn8N7LXNY4hONRRXHhrqkjBg
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Ywpk2OwVZc3lauTS9z4ksj9tOL846QRanRJMj-Yc_B9uRf3AB6Zp08Vfk0OWHubQrj6MRdzNOAnaFYDnPG_zCw
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiSldUIn0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.drfcdcLBV1bnpK72JxheIScl8XQADqbeElkjNzQivn7k8D6jKRtk1HYygIYPCaUAdIIJB_Vzy20W3qgSmZRJBQ
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifX0.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.iGok-XjgIiDl9Xqxa8swLmMVJrUNZD1tEJKklFuV2vO-4tKT8EI7e8EyQfNbYpqyCExDxNOB74KJq630WJ6CDw
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQiLCJkIjoiUWpNZ2JqeGhlVXByb3BJX0F6M3MzUHlwVTFQOVd3cjhWOEZqYUdyQzBFSSJ9LCJ0eXAiOiJkcG9wK2p3dCJ9.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.NBJVS-Tljloj6d4wHlg8JZMtVe4X3F09nkmjLX1szKaTVJ2lmuxGKiTTBAIKt73m7MdLBnrQiv6WwXMcV-H7DQ
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImNyaXQiOlsiZXhwIl0sImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.Dh9PZnXADTTxP_Ds08Ggxgf2s0OejqtzN1y6l8BxRB-zVgJGixbwumGu6s5egcG65kYBosHUbYil8tskgSEVAA
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJub25lIiwidHlwIjoiZHBvcCtqd3QiLCJqd2siOnsia3R5IjoiT0tQIiwiY3J2IjoiRWQyNTUxOSIsIngiOiJuUUY0Z24zV0R3ajNzRDhnX3NrRG4yWEh4RUI3WldTaWx1MmlERkJGdVk0In19.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJIUzI1NiIsInR5cCI6ImRwb3Arand0IiwiandrIjp7Imt0eSI6Im9jdCIsImsiOiJjMlZqY21WMCJ9fQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJpZC0xIn0.c2ln
            """#,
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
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
            "jkt": "DbM95ppF8Jz2P34i3YILzIKtlvy6m_6fQzjAKLD3vxU",
            "proof": #"""
            eyJhbGciOiJFZERTQSIsImp3ayI6eyJrdHkiOiJPS1AiLCJjcnYiOiJFZDI1NTE5IiwieCI6Im5RRjRnbjNXRHdqM3NEOGdfc2tEbjJYSHhFQjdaV1NpbHUyaURGQkZ1WTQifSwidHlwIjoiZHBvcCtqd3QifQ.eyJhdGgiOiJTV1BDdWlPX0xsYTFaZmh5MFJIODdMSnp1ZU9BUHZPRFV4cGNraGxfa2wwIiwiaHRtIjoiR0VUIiwiaHR1IjoiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20vb3JkZXJzIiwiaWF0IjoxNzAwMDAwMDAwLCJqdGkiOiJhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYWFhYSJ9.LjPIymTh9P3EN8PNsT_7IGRLqKh29Y_WFH0b2NGa1pyHHqFrv4iMNCRzE2uIhbiC5U9fKOeVJmpaCAtR9YfoAw
            """#,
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
private func DPoPVectors(_ one: Vector) async throws {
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

@Suite private struct DPoPTargets {
    @Test(arguments: dpopTargets)
    func writes(_ one: Vector) async throws {
        #expect(try await target(try #require(one["address"]?.string)) == one["htu"]?.string)
    }

    @Test(arguments: [
        ("https://a.example/%24%26%2B%3A%3D%40", "https://a.example/$&+:=@"),
        ("https://a.example/!*'();,", "https://a.example/%21%2A%27%28%29%3B%2C"),
        ("https://a.example/%ff%c3%a9", "https://a.example/%FF%C3%A9"),
    ])
    func escapesThePathAsTheOtherLibrariesDo(_ address: String, _ htu: String) async throws {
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

@Test private func DPoPNonce() async throws {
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
