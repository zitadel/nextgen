package com.zitadel.auth;

import com.zitadel.auth.jose.ZitadelPemSigner;
import java.math.BigInteger;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.KeyPair;
import java.security.KeyPairGenerator;
import java.security.MessageDigest;
import java.security.PrivateKey;
import java.security.PublicKey;
import java.security.SecureRandom;
import java.security.Signature;
import java.security.interfaces.ECPublicKey;
import java.security.spec.ECGenParameterSpec;
import java.security.spec.MGF1ParameterSpec;
import java.util.Arrays;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.function.Function;
import javax.crypto.Cipher;
import javax.crypto.KeyAgreement;
import javax.crypto.Mac;
import javax.crypto.spec.GCMParameterSpec;
import javax.crypto.spec.IvParameterSpec;
import javax.crypto.spec.OAEPParameterSpec;
import javax.crypto.spec.PSource;
import javax.crypto.spec.SecretKeySpec;

/** Throwaway keys for the tests. */
public final class TestKeys {
    public static KeyPair rsa(int bits) {
        try {
            var generator = KeyPairGenerator.getInstance("RSA");
            generator.initialize(bits);
            return generator.generateKeyPair();
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }

    public static KeyPair ec(String curve) {
        try {
            var generator = KeyPairGenerator.getInstance("EC");
            generator.initialize(new ECGenParameterSpec(curve));
            return generator.generateKeyPair();
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }

    public static KeyPair ed25519() {
        try {
            return KeyPairGenerator.getInstance("Ed25519").generateKeyPair();
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }

    public static String pem(KeyPair pair) {
        return "-----BEGIN PRIVATE KEY-----\n"
                + Base64.getMimeEncoder().encodeToString(pair.getPrivate().getEncoded())
                + "\n-----END PRIVATE KEY-----\n";
    }

    public static String pem() {
        return pem(ec("secp256r1"));
    }

    public static String base64(byte[] bytes) {
        return Base64.getUrlEncoder().withoutPadding().encodeToString(bytes);
    }

    public static String base64(String text) {
        return base64(text.getBytes(StandardCharsets.UTF_8));
    }

    public static String number(BigInteger value, int length) {
        var bytes = value.toByteArray();
        var fixed = new byte[length];
        var taken = Math.min(bytes.length, length);
        System.arraycopy(bytes, bytes.length - taken, fixed, length - taken, taken);
        return base64(fixed);
    }

    public static Map<String, Object> ecJwk(PublicKey key) {
        var point = ((ECPublicKey) key).getW();
        var length = (((ECPublicKey) key).getParams().getCurve().getField().getFieldSize() + 7) / 8;
        var jwk = new LinkedHashMap<String, Object>();
        jwk.put("kty", "EC");
        jwk.put("crv", length == 32 ? "P-256" : "P-384");
        jwk.put("x", number(point.getAffineX(), length));
        jwk.put("y", number(point.getAffineY(), length));
        return jwk;
    }

    public static String sign(PrivateKey key, String algorithm, String header, String claims) {
        try {
            var input = base64(header) + "." + base64(claims);
            var signature = Signature.getInstance(algorithm);
            signature.initSign(key);
            signature.update(input.getBytes(StandardCharsets.US_ASCII));
            return input + "." + base64(signature.sign());
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }

    public static String hmac(byte[] secret, String header, String claims) {
        var input = base64(header) + "." + base64(claims);
        return input + "." + base64(hmacSha256(secret, input.getBytes(StandardCharsets.US_ASCII)));
    }

    private static byte[] hmacSha256(byte[] secret, byte[] data) {
        try {
            var mac = Mac.getInstance("HmacSHA256");
            mac.init(new SecretKeySpec(secret, "HmacSHA256"));
            return mac.doFinal(data);
        } catch (GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }

    public static byte[] random(int length) {
        var bytes = new byte[length];
        new SecureRandom().nextBytes(bytes);
        return bytes;
    }

    public record Jwe(String algorithm, String encryption, PublicKey recipient, Function<KeyPair, String> header,
            byte[] plaintext, int contentKey, int initialValue, int tag, byte[] apu, byte[] apv) {
        public static Jwe of(String algorithm, String encryption, PublicKey recipient, String header) {
            var none = new byte[0];
            return new Jwe(algorithm, encryption, recipient, ignored -> header,
                    "hello".getBytes(StandardCharsets.UTF_8),
                    "A128GCM".equals(encryption) ? 16 : 32, 12, 16, none, none);
        }

        public Jwe header(Function<KeyPair, String> other) {
            return new Jwe(algorithm, encryption, recipient, other, plaintext, contentKey, initialValue, tag, apu, apv);
        }

        public Jwe plaintext(byte[] other) {
            return new Jwe(algorithm, encryption, recipient, header, other, contentKey, initialValue, tag, apu, apv);
        }

        public Jwe sizes(int key, int iv, int tagLength) {
            return new Jwe(algorithm, encryption, recipient, header, plaintext, key, iv, tagLength, apu, apv);
        }

        public Jwe parties(String first, String second) {
            return new Jwe(algorithm, encryption, recipient, header, plaintext, contentKey, initialValue, tag,
                    first.getBytes(StandardCharsets.UTF_8), second.getBytes(StandardCharsets.UTF_8));
        }

        public String seal() {
            try {
                var ephemeral = algorithm.startsWith("ECDH") ? ec("secp256r1") : null;
                var key = random(contentKey);
                var wrapped = new byte[0];
                if ("ECDH-ES".equals(algorithm)) {
                    key = derive(ephemeral.getPrivate(), encryption, contentKey);
                } else if ("ECDH-ES+A256KW".equals(algorithm)) {
                    var cipher = Cipher.getInstance("AESWrap");
                    cipher.init(Cipher.WRAP_MODE,
                            new SecretKeySpec(derive(ephemeral.getPrivate(), algorithm, 32), "AES"));
                    wrapped = cipher.wrap(new SecretKeySpec(key, "AES"));
                } else if ("RSA1_5".equals(algorithm)) {
                    var cipher = Cipher.getInstance("RSA/ECB/PKCS1Padding");
                    cipher.init(Cipher.ENCRYPT_MODE, recipient);
                    wrapped = cipher.doFinal(key);
                } else {
                    var cipher = Cipher.getInstance("RSA/ECB/OAEPPadding");
                    cipher.init(Cipher.ENCRYPT_MODE, recipient, new OAEPParameterSpec("SHA-256", "MGF1",
                            MGF1ParameterSpec.SHA256, PSource.PSpecified.DEFAULT));
                    wrapped = cipher.doFinal(key);
                }
                var protectedHeader = base64(header.apply(ephemeral));
                var aad = protectedHeader.getBytes(StandardCharsets.US_ASCII);
                var iv = random(initialValue);
                byte[] body;
                byte[] code;
                if ("A128CBC-HS256".equals(encryption)) {
                    iv = random(16);
                    var cipher = Cipher.getInstance("AES/CBC/PKCS5Padding");
                    cipher.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(Arrays.copyOfRange(key, 16, 32), "AES"),
                            new IvParameterSpec(iv));
                    body = cipher.doFinal(plaintext);
                    var data = ByteBuffer.allocate(aad.length + iv.length + body.length + 8)
                            .put(aad).put(iv).put(body).putLong(aad.length * 8L).array();
                    code = Arrays.copyOf(hmacSha256(Arrays.copyOf(key, 16), data), 16);
                } else {
                    var cipher = Cipher.getInstance("AES/GCM/NoPadding");
                    cipher.init(Cipher.ENCRYPT_MODE, new SecretKeySpec(key, "AES"), new GCMParameterSpec(tag * 8, iv));
                    cipher.updateAAD(aad);
                    var sealed = cipher.doFinal(plaintext);
                    body = Arrays.copyOf(sealed, sealed.length - tag);
                    code = Arrays.copyOfRange(sealed, sealed.length - tag, sealed.length);
                }
                return String.join(".", protectedHeader, base64(wrapped), base64(iv), base64(body), base64(code));
            } catch (GeneralSecurityException e) {
                throw new IllegalStateException(e);
            }
        }

        private byte[] derive(PrivateKey ephemeral, String name, int length) throws GeneralSecurityException {
            var agreement = KeyAgreement.getInstance("ECDH");
            agreement.init(ephemeral);
            agreement.doPhase(recipient, true);
            var secret = agreement.generateSecret();
            var label = name.getBytes(StandardCharsets.US_ASCII);
            var digest = MessageDigest.getInstance("SHA-256");
            var data = ByteBuffer.allocate(4 + secret.length + 4 + label.length + 4 + apu.length + 4 + apv.length + 4)
                    .putInt(1).put(secret).putInt(label.length).put(label).putInt(apu.length).put(apu)
                    .putInt(apv.length).put(apv).putInt(length * 8).array();
            return Arrays.copyOf(digest.digest(data), length);
        }
    }

    public static ZitadelPemSigner signer() {
        return new ZitadelPemSigner(pem(), "ES256", null);
    }
}
