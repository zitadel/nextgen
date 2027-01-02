//! The address check of the outbound MCP client: only public addresses are dialed.

use std::net::IpAddr;

/// True for an address that the public internet cannot reach, or that a cloud uses for itself.
pub(super) fn private(ip: IpAddr) -> bool {
    // An IPv4 address written as IPv6 is not in 2000::/3, so it is refused too.
    match ip {
        IpAddr::V4(v4) => {
            let [a, b, c, _] = v4.octets();
            // The ranges of the registry of IANA that are not the public internet.
            matches!(
                (a, b, c),
                (0 | 10 | 127 | 224.., _, _)
                    | (100, 64..128, _)
                    | (169, 254, _)
                    | (172, 16..32, _)
                    | (192, 0, 0 | 2)
                    | (192, 88, 99)
                    | (192, 168, _)
                    | (198, 18 | 19, _)
                    | (198, 51, 100)
                    | (203, 0, 113)
            )
        }
        IpAddr::V6(v6) => {
            let [first, second, ..] = v6.segments();
            // Only 2000::/3 is public, without protocol assignments with Teredo,
            // documentation and 6to4.
            !(0x2000..0x4000).contains(&first)
                || (first == 0x2001 && (second < 0x200 || second == 0xdb8))
                || first == 0x2002
                || (first == 0x3fff && second < 0x1000)
        }
    }
}
