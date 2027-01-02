package com.zitadel.auth.testkit;

import com.zitadel.auth.jose.ZitadelDecrypter;
import static com.zitadel.auth.testkit.Checks.*;

/** A decrypter opens its token and no changed one. */
public final class ZitadelDecrypterContract {
    private ZitadelDecrypterContract() {
    }

    public static void verify(ZitadelDecrypter decrypter, String jwe, String plaintext) {
        check(plaintext.equals(decrypter.decrypt(jwe)), "another text");
        int at = jwe.lastIndexOf('.') + 3;
        String changed = jwe.substring(0, at) + (jwe.charAt(at) == 'A' ? 'B' : 'A') + jwe.substring(at + 1);
        for (String bad : new String[] {changed, "a.b.c.d.e", ""}) {
            refused(() -> decrypter.decrypt(bad), "a changed token opens");
        }
    }
}
