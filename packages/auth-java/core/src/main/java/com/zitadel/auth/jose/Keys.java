package com.zitadel.auth.jose;

import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import java.io.ByteArrayOutputStream;
import java.math.BigInteger;
import java.security.AlgorithmParameters;
import java.security.GeneralSecurityException;
import java.security.KeyFactory;
import java.security.KeyPairGenerator;
import java.security.PrivateKey;
import java.security.PublicKey;
import java.security.SecureRandom;
import java.security.interfaces.ECPrivateKey;
import java.security.interfaces.ECPublicKey;
import java.security.interfaces.EdECPrivateKey;
import java.security.interfaces.EdECPublicKey;
import java.security.interfaces.RSAPrivateCrtKey;
import java.security.interfaces.RSAPublicKey;
import java.security.spec.ECFieldFp;
import java.security.spec.ECGenParameterSpec;
import java.security.spec.ECParameterSpec;
import java.security.spec.ECPoint;
import java.security.spec.ECPublicKeySpec;
import java.security.spec.EdECPoint;
import java.security.spec.EdECPublicKeySpec;
import java.security.spec.NamedParameterSpec;
import java.security.spec.PKCS8EncodedKeySpec;
import java.security.spec.RSAPublicKeySpec;
import java.util.Arrays;
import java.util.Base64;
import java.util.List;
import java.util.Map;

/** Reads JWK and PEM keys with the key factories of the JDK. */
final class Keys {
    private Keys() {
    }

    private static final List<String> PRIVATE = List.of("d", "p", "q", "dp", "dq", "qi", "oth", "k");

    /**
     * True for a public key in the one form that each Zitadel library reads: no private member,
     * canonical base64url, coordinates of the length of the curve and an RSA exponent that is odd, from 3
     * up to the largest signed 32-bit number.
     */
    static boolean usable(Map<String, Object> jwk) {
        if (PRIVATE.stream().anyMatch(jwk::containsKey)) {
            return false;
        }
        try {
            Object kty = jwk.get("kty");
            if ("RSA".equals(kty)) {
                BigInteger e = number(jwk, "e");
                return bytes(jwk, "n").length > 0 && e.compareTo(BigInteger.valueOf(3)) >= 0 && e.bitLength() <= 31
                        && e.testBit(0);
            }
            if ("EC".equals(kty)) {
                int length = coordinate(Json.text(jwk.get("crv")));
                return bytes(jwk, "x").length == length && bytes(jwk, "y").length == length;
            }
            return "OKP".equals(kty) && bytes(jwk, "x").length == 32;
        } catch (IllegalArgumentException e) {
            return false;
        }
    }

    private static int coordinate(String curve) {
        return switch (String.valueOf(curve)) {
            case "P-256" -> 32;
            case "P-384" -> 48;
            case "P-521" -> 66;
            default -> -1;
        };
    }

    static byte[] bytes(Map<String, Object> jwk, String name) {
        if (!(jwk.get(name) instanceof String text)) {
            throw new IllegalArgumentException("missing " + name);
        }
        return Bytes.fromBase64Url(text);
    }

    private static BigInteger number(Map<String, Object> jwk, String name) {
        return new BigInteger(1, bytes(jwk, name));
    }

    static ECParameterSpec curve(String crv) throws GeneralSecurityException {
        AlgorithmParameters parameters = AlgorithmParameters.getInstance("EC");
        parameters.init(new ECGenParameterSpec(switch (crv) {
            case "P-256" -> "secp256r1";
            case "P-384" -> "secp384r1";
            default -> throw new GeneralSecurityException("curve");
        }));
        return parameters.getParameterSpec(ECParameterSpec.class);
    }

    static PublicKey publicKey(Map<String, Object> jwk) throws GeneralSecurityException {
        String kty = Json.text(jwk.get("kty"));
        if ("RSA".equals(kty)) {
            BigInteger n = number(jwk, "n");
            // The smallest RSA key that is accepted, RFC 8725.
            if (n.bitLength() < 2048) {
                throw new GeneralSecurityException("RSA key is too short");
            }
            return KeyFactory.getInstance("RSA").generatePublic(new RSAPublicKeySpec(n, number(jwk, "e")));
        }
        if ("EC".equals(kty)) {
            ECParameterSpec spec = curve(Json.text(jwk.get("crv")));
            BigInteger x = number(jwk, "x");
            BigInteger y = number(jwk, "y");
            // The point must be on the curve.
            BigInteger p = ((ECFieldFp) spec.getCurve().getField()).getP();
            BigInteger right = x.pow(3).add(spec.getCurve().getA().multiply(x)).add(spec.getCurve().getB()).mod(p);
            if (x.compareTo(p) >= 0 || y.compareTo(p) >= 0 || !y.pow(2).mod(p).equals(right)) {
                throw new GeneralSecurityException("point");
            }
            return KeyFactory.getInstance("EC").generatePublic(new ECPublicKeySpec(new ECPoint(x, y), spec));
        }
        if ("OKP".equals(kty) && "Ed25519".equals(jwk.get("crv"))) {
            byte[] raw = bytes(jwk, "x");
            if (raw.length != 32) {
                throw new GeneralSecurityException("key");
            }
            boolean odd = (raw[31] & 0x80) != 0;
            byte[] big = new byte[32];
            for (int i = 0; i < 32; i++) {
                big[i] = raw[31 - i];
            }
            big[0] &= 0x7f;
            return KeyFactory.getInstance("Ed25519").generatePublic(
                    new EdECPublicKeySpec(NamedParameterSpec.ED25519, new EdECPoint(odd, new BigInteger(1, big))));
        }
        throw new GeneralSecurityException("key type");
    }

    private static byte[] der(int tag, byte[]... parts) {
        byte[] body = Bytes.concat(parts);
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        out.write(tag);
        if (body.length >= 128) {
            byte[] size = BigInteger.valueOf(body.length).toByteArray();
            int from = size[0] == 0 ? 1 : 0;
            out.write(128 + size.length - from);
            out.write(size, from, size.length - from);
        } else {
            out.write(body.length);
        }
        out.writeBytes(body);
        return out.toByteArray();
    }

    /** The PKCS#8 bytes of a PEM private key. ZITADEL key files hold PKCS#1 RSA keys. */
    static byte[] pkcs8(String pem) {
        boolean pkcs1 = pem.contains("BEGIN RSA PRIVATE KEY");
        if (!pkcs1 && !pem.contains("BEGIN PRIVATE KEY")) {
            throw new IllegalArgumentException("not a private key");
        }
        byte[] body = Base64.getDecoder().decode(pem.replaceAll("-----[^-]+-----|\\s", ""));
        if (!pkcs1) {
            return body;
        }
        byte[] rsa = der(0x30, der(0x06, new byte[] {42, (byte) 134, 72, (byte) 134, (byte) 247, 13, 1, 1, 1}),
                der(0x05));
        return der(0x30, der(0x02, new byte[] {0}), rsa, der(0x04, body));
    }

    static PrivateKey privateKey(String pem, String family) throws GeneralSecurityException {
        return KeyFactory.getInstance(family).generatePrivate(new PKCS8EncodedKeySpec(pkcs8(pem)));
    }

    /** The public members of the private key, as a JWK. */
    static Map<String, Object> publicJwk(PrivateKey key) throws GeneralSecurityException {
        if (key instanceof RSAPrivateCrtKey rsa) {
            if (rsa.getModulus().bitLength() < 2048) {
                throw new GeneralSecurityException("RSA key is too short");
            }
            return Json.of("kty", "RSA", "n", unsigned(rsa.getModulus(), 0), "e", unsigned(rsa.getPublicExponent(), 0));
        }
        if (key instanceof ECPrivateKey ec) {
            ECParameterSpec spec = ec.getParams();
            int size = spec.getCurve().getField().getFieldSize();
            String crv = size == 256 ? "P-256" : size == 384 ? "P-384" : null;
            if (crv == null || !curve(crv).getCurve().equals(spec.getCurve())) {
                throw new GeneralSecurityException("curve");
            }
            ECPoint point = multiply(spec, ec.getS());
            return Json.of("kty", "EC", "crv", crv, "x", unsigned(point.getAffineX(), size / 8), "y",
                    unsigned(point.getAffineY(), size / 8));
        }
        if (key instanceof EdECPrivateKey ed) {
            byte[] seed = ed.getBytes().orElseThrow(() -> new GeneralSecurityException("key"));
            // The key pair generator of the JDK takes the private key from the random source,
            // so the seed gives back the public key.
            KeyPairGenerator generator = KeyPairGenerator.getInstance("Ed25519");
            generator.initialize(NamedParameterSpec.ED25519, new SecureRandom() {
                @Override
                public void nextBytes(byte[] out) {
                    System.arraycopy(seed, 0, out, 0, Math.min(out.length, seed.length));
                }
            });
            var pair = generator.generateKeyPair();
            byte[] made = ((EdECPrivateKey) pair.getPrivate()).getBytes().orElseThrow();
            if (!Arrays.equals(made, seed)) {
                throw new GeneralSecurityException("cannot derive the public key");
            }
            EdECPoint point = ((EdECPublicKey) pair.getPublic()).getPoint();
            byte[] big = fixed(point.getY(), 32);
            byte[] little = new byte[32];
            for (int i = 0; i < 32; i++) {
                little[i] = big[31 - i];
            }
            if (point.isXOdd()) {
                little[31] |= (byte) 0x80;
            }
            return Json.of("kty", "OKP", "crv", "Ed25519", "x", Bytes.base64Url(little));
        }
        throw new GeneralSecurityException("key type");
    }

    private static ECPoint multiply(ECParameterSpec spec, BigInteger scalar) {
        BigInteger p = ((ECFieldFp) spec.getCurve().getField()).getP();
        BigInteger a = spec.getCurve().getA();
        ECPoint result = null;
        for (int i = scalar.bitLength() - 1; i >= 0; i--) {
            result = add(result, result, p, a);
            if (scalar.testBit(i)) {
                result = add(result, spec.getGenerator(), p, a);
            }
        }
        return result;
    }

    private static ECPoint add(ECPoint first, ECPoint second, BigInteger p, BigInteger a) {
        if (first == null) {
            return second;
        }
        if (second == null) {
            return first;
        }
        BigInteger x1 = first.getAffineX();
        BigInteger y1 = first.getAffineY();
        BigInteger x2 = second.getAffineX();
        BigInteger y2 = second.getAffineY();
        BigInteger slope;
        if (x1.equals(x2)) {
            if (y1.add(y2).mod(p).signum() == 0) {
                return null;
            }
            slope = x1.pow(2).multiply(BigInteger.valueOf(3)).add(a).multiply(y1.shiftLeft(1).modInverse(p)).mod(p);
        } else {
            slope = y2.subtract(y1).multiply(x2.subtract(x1).mod(p).modInverse(p)).mod(p);
        }
        BigInteger x = slope.pow(2).subtract(x1).subtract(x2).mod(p);
        return new ECPoint(x, slope.multiply(x1.subtract(x)).subtract(y1).mod(p));
    }

    static byte[] fixed(BigInteger value, int length) {
        byte[] raw = value.toByteArray();
        int from = raw.length > 1 && raw[0] == 0 ? 1 : 0;
        int size = Math.max(length, raw.length - from);
        byte[] out = new byte[size];
        System.arraycopy(raw, from, out, size - (raw.length - from), raw.length - from);
        return out;
    }

    private static String unsigned(BigInteger value, int length) {
        return Bytes.base64Url(fixed(value, length));
    }
}
