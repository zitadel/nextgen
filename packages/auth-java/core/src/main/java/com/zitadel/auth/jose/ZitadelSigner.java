package com.zitadel.auth.jose;

/** Signs bytes, also with a key in an external key service. ECDSA signatures are r and s joined. */
public interface ZitadelSigner {
    byte[] sign(byte[] data);

    ZitadelPublicKey publicKey();
}
