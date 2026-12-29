import Foundation
import Testing

@testable import ZitadelAuth

@Test private func base64URLWritesTheUnpaddedAlphabet() {
    #expect(Base64URL.encode("ab") == "YWI")
    #expect(Base64URL.encode(Data([0xfb, 0xff])) == "-_8")
}

@Test private func base64URLReadsOnlyTheCanonicalForm() {
    #expect(Base64URL.decode("YWI") == Data("ab".utf8))
    #expect(Base64URL.decode("YWI=") == nil)
    #expect(Base64URL.decode("Y") == nil)
}

@Test private func formEncodesAComponent() {
    #expect(ZitadelForm.encodeComponent("a b&c") == "a+b%26c")
    #expect(ZitadelForm.encodeComponent("-._*~") == "-._*%7E")
}

@Test private func formDecodesAComponent() {
    #expect(ZitadelForm.decodeComponent("a+b%26c") == "a b&c")
    #expect(ZitadelForm.decodeComponent("a+b", plusIsSpace: false) == "a+b")
}

@Test private func formRoundTripsPairs() {
    let pairs = [("redirect_uri", "https://a.example/cb?x=1"), ("scope", "openid profile")]
    let decoded = ZitadelForm.decode(ZitadelForm.encode(pairs))
    #expect(decoded.map(\.0) == ["redirect_uri", "scope"])
    #expect(decoded.map(\.1) == ["https://a.example/cb?x=1", "openid profile"])
}
