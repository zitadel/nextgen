package com.zitadel.auth.jose;

/** Opens an encrypted body, RFC 7516. */
public interface ZitadelDecrypter {
    String decrypt(String token);
}
