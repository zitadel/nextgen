package com.zitadel.auth.jose;

/** One signature type. */
public interface ZitadelAlgorithm {
    String name();

    boolean verify(ZitadelPublicKey key, byte[] data, byte[] signature);
}
