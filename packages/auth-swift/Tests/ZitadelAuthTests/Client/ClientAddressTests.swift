import Testing

@testable import ZitadelAuth

private let sharedPrivate = [
    "0.0.0.0", "0.1.2.3", "10.0.0.1", "100.64.0.1", "100.100.100.200", "127.0.0.1", "169.254.169.254",
    "172.16.0.1", "192.0.0.192", "192.0.2.1", "192.88.99.1", "192.168.1.1", "198.18.0.1", "198.19.255.1",
    "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255", "::", "::1", "::127.0.0.1",
    "::ffff:127.0.0.1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::a00:1", "100::1", "2001::1", "2001:db8::1",
    "2002:7f00:1::", "3fff::1", "fc00::1", "fd00::1", "fe80::1", "fec0::1", "ff02::1",
]
private let sharedPublic = [
    "1.1.1.1", "8.8.8.8", "100.128.0.1", "193.0.0.1", "2001:4860:4860::8888", "2606:4700:4700::1111",
]
private let specialAddresses = [
    "::7f00:1", "0:0:0:0:0:ffff:127.0.0.1", "64:ff9b::7f00:1", "64:ff9b:1::a00:1", "2002:7f00:1::",
    "2001:0:4136:e378::1", "2001:db8::1", "3fff::1", "fec0::1", "ff02::1", "100::1", "192.0.0.192", "192.0.2.1",
    "192.88.99.1", "198.18.0.1", "198.19.255.255", "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1",
    "255.255.255.255", "not an address", "fe80::1%en0",
]

@Test("refuses the shared address %s", arguments: sharedPrivate)
private func RefusesASharedPrivateAddress(_ address: String) {
    #expect(isPrivateAddress(address))
}

@Test("allows the shared address %s", arguments: sharedPublic)
private func AllowsASharedPublicAddress(_ address: String) {
    #expect(!isPrivateAddress(address))
}

@Test("refuses %s", arguments: ["127.0.0.1", "10.1.2.3", "169.254.169.254", "::1", "fd00::1", "::ffff:7f00:1"])
private func RefusesAPrivateAddress(_ address: String) {
    #expect(isPrivateAddress(address))
}

@Test("refuses the special address %s", arguments: specialAddresses)
private func RefusesASpecialAddress(_ address: String) {
    #expect(isPrivateAddress(address))
}

@Test("takes %s", arguments: ["93.184.216.34", "172.32.0.1", "2606:4700::1111"])
private func TakesAPublicAddress(_ address: String) {
    #expect(!isPrivateAddress(address))
}

@Test private func privateAddressVectors() async throws {
    let privateAddresses = [
        "0.0.0.0", "0.1.2.3", "10.0.0.1", "100.64.0.1", "100.100.100.200", "127.0.0.1", "169.254.169.254",
        "172.16.0.1", "192.0.0.192", "192.0.2.1", "192.88.99.1", "192.168.1.1", "198.18.0.1", "198.19.255.1",
        "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255",
        "012.0.0.1", "8.8.8.010", "198.19.255.255",
        "::", "::1", "::127.0.0.1", "::ffff:127.0.0.1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::a00:1", "100::1",
        "2001::1", "2001:db8::1", "2002:7f00:1::", "3fff::1", "fc00::1", "fd00::1", "fe80::1", "fec0::1", "ff02::1",
        "::7f00:1", "0:0:0:0:0:ffff:127.0.0.1", "64:ff9b::7f00:1", "2001:0:4136:e378::1", "not an address", "fe80::1%en0",
    ]
    let publicAddresses = [
        "1.1.1.1", "8.8.8.8", "100.128.0.1", "193.0.0.1", "2001:4860:4860::8888", "2606:4700:4700::1111",
    ]
    for address in privateAddresses { #expect(isPrivateAddress(address), "\(address)") }
    for address in publicAddresses { #expect(!isPrivateAddress(address), "\(address)") }
}

@Test("gives the addresses of a host") private func resolvesALiteralAddressToItself() throws {
    #expect(try resolveHost("127.0.0.1") == ["127.0.0.1"])
}
