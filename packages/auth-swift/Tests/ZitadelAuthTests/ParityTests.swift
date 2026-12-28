import Foundation
import Testing

private let package = URL(fileURLWithPath: #filePath)
    .deletingLastPathComponent().appendingPathComponent("../..").standardized

/// The public Zitadel types of the sources are those of the section of this library.
@Test func Parity() throws {
    let shared = try ZitadelParity.json(package.appendingPathComponent("../auth-testdata/parity.json"))
    let section =
        try shared["swift"] ?? ZitadelParity.json(package.appendingPathComponent("parity-section.json"))
    let wanted = Set((section as? [String: [String]] ?? [:]).values.joined())
    #expect(wanted.subtracting(try ZitadelParity.types()).sorted() == [])
    #expect(try ZitadelParity.types().subtracting(wanted).sorted() == [])
}

private enum ZitadelParity {
    static func json(_ url: URL) throws -> [String: Any] {
        try JSONSerialization.jsonObject(with: try Data(contentsOf: url)) as? [String: Any] ?? [:]
    }

    static func types() throws -> Set<String> {
        let declaration = /(?m)^public (?:final )?(?:struct|class|enum|actor|protocol|typealias) (Zitadel\w+)/
        var found: Set<String> = []
        let roots = [
            "Sources", "vapor-adapter/Sources", "hummingbird-adapter/Sources", "mcp-adapter/Sources",
        ]
        for root in roots {
            let files = FileManager.default.enumerator(atPath: package.appendingPathComponent(root).path)
            while let file = files?.nextObject() as? String {
                guard file.hasSuffix(".swift") else { continue }
                let url = package.appendingPathComponent(root).appendingPathComponent(file)
                for match in try String(contentsOf: url, encoding: .utf8).matches(of: declaration) {
                    found.insert(String(match.1))
                }
            }
        }
        return found
    }
}
