package com.zitadel.auth.port;

/** The source of random bytes. */
@FunctionalInterface
public interface ZitadelRandom {
    void nextBytes(byte[] bytes);

    default byte[] bytes(int count) {
        byte[] out = new byte[count];
        nextBytes(out);
        return out;
    }

    static ZitadelRandom secure() {
        java.security.SecureRandom random = new java.security.SecureRandom();
        return random::nextBytes;
    }
}
