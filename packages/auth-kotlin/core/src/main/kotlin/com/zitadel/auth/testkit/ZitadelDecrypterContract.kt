package com.zitadel.auth.testkit

import com.zitadel.auth.jose.ZitadelDecrypter
import com.zitadel.auth.testkit.Checks.check
import com.zitadel.auth.testkit.Checks.refused

/**
 * The contract of a decrypter: it opens its own token to the expected text, and it refuses a token
 * that was changed, or that is not a token at all. A decrypter that opens a changed token fails
 * with an [AssertionError].
 */
object ZitadelDecrypterContract {
    /**
     * Decrypts the token and checks the plaintext. It then changes one character in the encrypted
     * key part and checks that the decrypter refuses that token, a token of five parts, and an
     * empty text.
     */
    fun verify(decrypter: ZitadelDecrypter, jwe: String, plaintext: String) {
        check(plaintext == decrypter.decrypt(jwe), "another text")
        val at = jwe.lastIndexOf('.') + 3
        val flipped = if (jwe[at] == 'A') 'B' else 'A'
        val changed = jwe.substring(0, at) + flipped + jwe.substring(at + 1)
        for (bad in listOf(changed, "a.b.c.d.e", "")) {
            refused({ decrypter.decrypt(bad) }, "a changed token opens")
        }
    }
}
