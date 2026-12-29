import Testing

@testable import ZitadelAuth

@Test private func addressesAreWrittenAsAServerReadsThem() {
    #expect(normalizedHref("https://example.com/a/./b/../c") == "https://example.com/a/c")
    #expect(normalizedHref("HTTPS://EXAMPLE.COM:443/x") == "https://example.com/x")
}

@Test private func aTextThatIsNotAnAbsoluteAddressHasNoHref() {
    #expect(normalizedHref("example.com/x") == nil)
}
