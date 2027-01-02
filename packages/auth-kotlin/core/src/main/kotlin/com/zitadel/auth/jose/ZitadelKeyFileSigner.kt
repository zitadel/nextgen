package com.zitadel.auth.jose

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelKeyId
import com.zitadel.auth.internal.Json

/**
 * A signer from the JSON key file of a ZITADEL service account or application. The file holds the
 * PEM key, its key ID and the `userId` of a service account or the `clientId` of an application. A
 * file that is not a JSON object or lacks one of these members is refused with a configuration
 * error for the field `keyFile`.
 */
class ZitadelKeyFileSigner
private constructor(
    pem: String,
    keyId: String,
    val subject: String,
) : ZitadelPemSigner(pem, "RS256", ZitadelKeyId.of(keyId)) {
    /**
     * The key file parser of the library. It reads the text as a JSON object and takes the subject
     * from `userId`, or from `clientId` when `userId` is absent.
     */
    companion object {
        /**
         * The signer of a key file. Text that is not a JSON object throws a configuration error for
         * the field `keyFile`, as does a file without a PEM key, a key ID or a subject.
         */
        fun of(content: String): ZitadelKeyFileSigner {
            val file: Map<String, Any?> =
                try {
                    Json.`object`(content)
                } catch (e: IllegalArgumentException) {
                    emptyMap()
                }
            val subject = file["userId"] ?: file["clientId"]
            val pem = file["key"] as? String
            val keyId = file["keyId"] as? String
            val who = subject as? String
            if (pem == null || keyId == null || who == null) {
                throw ZitadelAuthException.config("keyFile")
            }
            return ZitadelKeyFileSigner(pem, keyId, who)
        }
    }
}
