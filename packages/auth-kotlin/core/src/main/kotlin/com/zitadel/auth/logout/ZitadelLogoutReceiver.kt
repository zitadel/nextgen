package com.zitadel.auth.logout

import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse

/**
 * Receives a logout that the identity server sends to the application. The answer is what the
 * server reads: 200 when the logout was applied, 400 or 503 when it was refused or could not be
 * applied, and 405 for any method other than POST.
 */
fun interface ZitadelLogoutReceiver {
    /** The answer to one logout message from the server. */
    fun receive(request: ZitadelHttpRequest): ZitadelHttpResponse
}
