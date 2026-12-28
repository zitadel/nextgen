package com.zitadel.auth.credential;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Bytes;
import java.security.GeneralSecurityException;
import java.security.SecureRandom;
import java.util.Arrays;
import java.util.List;
import javax.crypto.Cipher;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.SecretKeySpec;

/**
 * Seals text with AES-256-GCM: {@code base64url(0x01 || nonce(12) || ciphertext and tag)}. The first secret
 * seals, every secret can open. The format is shared by all Zitadel auth libraries.
 */
public final class ZitadelSealer {
    private static final SecureRandom RANDOM = new SecureRandom();
    private final List<ZitadelSecret> secrets;

    public ZitadelSealer(List<ZitadelSecret> secrets) {
        if (secrets == null || secrets.isEmpty()
                || secrets.stream().anyMatch(one -> Bytes.utf8(one.reveal()).length < 32)) {
            throw ZitadelAuthException.config("secrets");
        }
        this.secrets = List.copyOf(secrets);
    }

    public String seal(String purpose, String plain) {
        byte[] nonce = new byte[12];
        RANDOM.nextBytes(nonce);
        try {
            byte[] sealed = cipher(Cipher.ENCRYPT_MODE, secrets.get(0), purpose, nonce).doFinal(Bytes.utf8(plain));
            return Bytes.base64Url(Bytes.concat(new byte[] {1}, nonce, sealed));
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }

    /** The text, or null if the value was not sealed by one of the secrets for the purpose. */
    public String open(String purpose, String value) {
        byte[] raw;
        try {
            raw = Bytes.fromBase64Url(value);
        } catch (IllegalArgumentException e) {
            return null;
        }
        if (raw.length < 29 || raw[0] != 1) {
            return null;
        }
        for (ZitadelSecret secret : secrets) {
            try {
                Cipher cipher = cipher(Cipher.DECRYPT_MODE, secret, purpose, Arrays.copyOfRange(raw, 1, 13));
                return new String(cipher.doFinal(raw, 13, raw.length - 13), java.nio.charset.StandardCharsets.UTF_8);
            } catch (GeneralSecurityException e) {
                // The next secret may open it.
            }
        }
        return null;
    }

    private static Cipher cipher(int mode, ZitadelSecret secret, String purpose, byte[] nonce)
            throws GeneralSecurityException {
        // HKDF-SHA256 without salt, one block.
        byte[] prk = Bytes.hmacSha256(new byte[32], Bytes.utf8(secret.reveal()));
        byte[] key = Bytes.hmacSha256(prk, Bytes.concat(Bytes.utf8("zitadel/v1/" + purpose), new byte[] {1}));
        Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(mode, new SecretKeySpec(key, "AES"), new GCMParameterSpec(128, nonce));
        cipher.updateAAD(Bytes.utf8(purpose));
        return cipher;
    }
}
