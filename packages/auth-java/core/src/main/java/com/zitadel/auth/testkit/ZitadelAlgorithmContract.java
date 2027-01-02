package com.zitadel.auth.testkit;

import com.zitadel.auth.jose.ZitadelAlgorithm;
import com.zitadel.auth.jose.ZitadelPublicKey;
import java.util.Arrays;
import static com.zitadel.auth.testkit.Checks.check;

/** An algorithm accepts only the signature of the data. */
public final class ZitadelAlgorithmContract {
    private ZitadelAlgorithmContract() {
    }

    public static void verify(ZitadelAlgorithm algorithm, ZitadelPublicKey key, byte[] data, byte[] signature) {
        check(!algorithm.name().isEmpty() && !algorithm.name().equals("none"), "the name");
        check(algorithm.verify(key, data, signature), "a valid signature is refused");
        byte[] changed = signature.clone();
        changed[changed.length / 2] ^= 1;
        check(!algorithm.verify(key, data, changed), "a changed signature passes");
        check(!algorithm.verify(key, Arrays.copyOf(data, data.length + 1), signature), "changed data passes");
        check(!algorithm.verify(key, data, new byte[0]), "an empty signature passes");
    }
}
