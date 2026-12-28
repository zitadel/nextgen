package com.zitadel.auth.jose;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import java.security.GeneralSecurityException;
import java.security.PrivateKey;
import java.security.PublicKey;
import java.security.interfaces.RSAPrivateKey;
import java.security.spec.MGF1ParameterSpec;
import java.util.Map;
import javax.crypto.Cipher;
import javax.crypto.KeyAgreement;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.OAEPParameterSpec;
import javax.crypto.spec.PSource;
import javax.crypto.spec.SecretKeySpec;

/**
 * Opens a JWE with a PEM private key: {@code RSA-OAEP-256} with an RSA key of at least 2048 bits, or
 * {@code ECDH-ES+A256KW} with a P-256 key, each with {@code A256GCM}.
 */
public final class ZitadelPemDecrypter implements ZitadelDecrypter {
    private final String algorithm;
    private final PrivateKey key;

    public ZitadelPemDecrypter(String pem) {
        this(pem, "RSA-OAEP-256");
    }

    public ZitadelPemDecrypter(String pem, String algorithm) {
        this.algorithm = algorithm;
        if (pem == null || !pem.contains("PRIVATE KEY")
                || !(algorithm.equals("RSA-OAEP-256") || algorithm.equals("ECDH-ES+A256KW"))) {
            throw ZitadelAuthException.config("decrypter");
        }
        try {
            boolean rsa = algorithm.equals("RSA-OAEP-256");
            key = Keys.privateKey(pem, rsa ? "RSA" : "EC");
            if (key instanceof RSAPrivateKey found && found.getModulus().bitLength() < 2048) {
                throw new GeneralSecurityException("RSA key is too short");
            }
            if (!rsa && !"P-256".equals(Keys.publicJwk(key).get("crv"))) {
                throw new GeneralSecurityException("curve");
            }
        } catch (GeneralSecurityException | IllegalArgumentException e) {
            throw ZitadelAuthException.config("decrypter", e);
        }
    }

    @Override
    public String decrypt(String token) {
        try {
            String[] parts = unpadded(token).split("\\.", -1);
            if (parts.length != 5) {
                throw new IllegalArgumentException("malformed");
            }
            byte[] head = Bytes.fromBase64Url(parts[0]);
            byte[] wrapped = Bytes.fromBase64Url(parts[1]);
            byte[] iv = Bytes.fromBase64Url(parts[2]);
            byte[] ciphertext = Bytes.fromBase64Url(parts[3]);
            byte[] tag = Bytes.fromBase64Url(parts[4]);
            Map<String, Object> header = Json.object(Bytes.strictUtf8(head));
            if (header.containsKey("crit") || header.containsKey("zip") || !"A256GCM".equals(header.get("enc"))
                    || iv.length != 12 || tag.length != 16) {
                throw new IllegalArgumentException("header");
            }
            Cipher cipher = Cipher.getInstance("AES/GCM/NoPadding");
            cipher.init(Cipher.DECRYPT_MODE, contentKey(header, wrapped), new GCMParameterSpec(128, iv));
            cipher.updateAAD(Bytes.utf8(parts[0]));
            return Bytes.strictUtf8(cipher.doFinal(Bytes.concat(ciphertext, tag)));
        } catch (GeneralSecurityException | IllegalArgumentException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID, e);
        }
    }

    /** Only these four characters are removed, as in each Zitadel library. */
    private static String unpadded(String token) {
        String space = " \t\r\n";
        int start = 0;
        int end = token.length();
        while (start < end && space.indexOf(token.charAt(start)) >= 0) {
            start++;
        }
        while (end > start && space.indexOf(token.charAt(end - 1)) >= 0) {
            end--;
        }
        return token.substring(start, end);
    }

    private SecretKeySpec contentKey(Map<String, Object> header, byte[] wrapped) throws GeneralSecurityException {
        if ("RSA-OAEP-256".equals(header.get("alg")) && algorithm.equals("RSA-OAEP-256")) {
            Cipher rsa = Cipher.getInstance("RSA/ECB/OAEPPadding");
            rsa.init(Cipher.DECRYPT_MODE, key,
                    new OAEPParameterSpec("SHA-256", "MGF1", MGF1ParameterSpec.SHA256, PSource.PSpecified.DEFAULT));
            byte[] raw = rsa.doFinal(wrapped);
            if (raw.length != 32) {
                throw new GeneralSecurityException("content key");
            }
            return new SecretKeySpec(raw, "AES");
        }
        Map<String, Object> epk = Json.map(header.get("epk"));
        if (!"ECDH-ES+A256KW".equals(header.get("alg")) || !algorithm.equals("ECDH-ES+A256KW")
                || !"EC".equals(epk.get("kty")) || !"P-256".equals(epk.get("crv")) || epk.containsKey("d")
                || Keys.bytes(epk, "x").length != 32 || Keys.bytes(epk, "y").length != 32 || wrapped.length != 40) {
            throw new GeneralSecurityException("algorithm");
        }
        // The import refuses a point that is not on the curve.
        PublicKey peer = Keys.publicKey(epk);
        KeyAgreement agreement = KeyAgreement.getInstance("ECDH");
        agreement.init(key);
        agreement.doPhase(peer, true);
        // The Concat KDF of RFC 7518 section 4.6, one round for a key of 256 bits.
        byte[] input = Bytes.concat(number(1), agreement.generateSecret(), sized(Bytes.utf8("ECDH-ES+A256KW")),
                sized(party(header, "apu")), sized(party(header, "apv")), number(256));
        Cipher unwrap = Cipher.getInstance("AESWrap");
        unwrap.init(Cipher.UNWRAP_MODE, new SecretKeySpec(Bytes.sha256(input), "AES"));
        return (SecretKeySpec) new SecretKeySpec(unwrap.unwrap(wrapped, "AES", Cipher.SECRET_KEY).getEncoded(), "AES");
    }

    private static byte[] number(int value) {
        return new byte[] {(byte) (value >>> 24), (byte) (value >>> 16), (byte) (value >>> 8), (byte) value};
    }

    private static byte[] sized(byte[] value) {
        return Bytes.concat(number(value.length), value);
    }

    private static byte[] party(Map<String, Object> header, String name) {
        return header.containsKey(name) ? Keys.bytes(header, name) : new byte[0];
    }
}
