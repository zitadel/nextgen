import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func AResultThatPassesCanAddHeaders() {
    var headers = ZitadelHeaders()
    headers.add("set-cookie", "a=mine")
    let out = withSessionCookies(ZitadelHttpResponse(status: 200, headers: headers), ["a=theirs", "b=1"])
    #expect(out.headers.values("set-cookie") == ["a=mine", "b=1"])
}
