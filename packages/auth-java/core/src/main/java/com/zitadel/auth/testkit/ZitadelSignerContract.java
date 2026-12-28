package com.zitadel.auth.testkit;

import com.zitadel.auth.jose.ZitadelSigner;
import com.zitadel.auth.jose.ZitadelStandardAlgorithms;
import java.nio.charset.StandardCharsets;

/** A signer signs what its public key verifies. */
public final class ZitadelSignerContract {
    private ZitadelSignerContract() {
    }

    public static void verify(ZitadelSigner signer) {
        byte[] data = "header.payload".getBytes(StandardCharsets.UTF_8);
        var key = signer.publicKey();
        var algorithm = ZitadelStandardAlgorithms.all().stream().filter(a -> a.name().equals(key.algorithm()))
                .findFirst().orElseThrow(() -> new AssertionError("unknown algorithm " + key.algorithm()));
        ZitadelAlgorithmContract.verify(algorithm, key, data, signer.sign(data));
    }
}
