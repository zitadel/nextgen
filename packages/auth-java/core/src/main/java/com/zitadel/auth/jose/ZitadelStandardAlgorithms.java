package com.zitadel.auth.jose;

import java.security.GeneralSecurityException;
import java.security.Signature;
import java.security.spec.MGF1ParameterSpec;
import java.security.spec.PSSParameterSpec;
import java.util.List;

/** RS256, PS256, ES256, ES384 and EdDSA. {@code none} and HMAC are never accepted. */
public final class ZitadelStandardAlgorithms {
    private ZitadelStandardAlgorithms() {
    }

    private record Standard(String name) implements ZitadelAlgorithm {
        @Override
        public boolean verify(ZitadelPublicKey key, byte[] data, byte[] signature) {
            if (!name.equals(key.algorithm())) {
                return false;
            }
            try {
                java.util.Map<String, Object> jwk = new java.util.LinkedHashMap<>(key.jwk());
                jwk.remove("alg");
                jwk.remove("use");
                jwk.remove("key_ops");
                if (!Keys.usable(jwk) || !family(name).equals(jwk.get("kty")) || !curveFits(jwk.get("crv"))) {
                    return false;
                }
                int length = name.equals("ES256") ? 64 : name.equals("ES384") ? 96 : 0;
                if (length != 0 && signature.length != length) {
                    return false;
                }
                Signature verifier = signature(name);
                verifier.initVerify(Keys.publicKey(jwk));
                verifier.update(data);
                return verifier.verify(signature);
            } catch (GeneralSecurityException | IllegalArgumentException e) {
                return false;
            }
        }

        private boolean curveFits(Object crv) {
            return switch (name) {
                case "ES256" -> "P-256".equals(crv);
                case "ES384" -> "P-384".equals(crv);
                case "EdDSA" -> "Ed25519".equals(crv);
                default -> true;
            };
        }
    }

    private static final List<ZitadelAlgorithm> ALL = List.of(new Standard("RS256"), new Standard("PS256"),
            new Standard("ES256"), new Standard("ES384"), new Standard("EdDSA"));

    public static List<ZitadelAlgorithm> all() {
        return ALL;
    }

    static String family(String name) {
        return switch (name) {
            case "RS256", "PS256" -> "RSA";
            case "ES256", "ES384" -> "EC";
            default -> "OKP";
        };
    }

    static Signature signature(String name) throws GeneralSecurityException {
        return switch (name) {
            case "RS256" -> Signature.getInstance("SHA256withRSA");
            case "PS256" -> {
                Signature pss = Signature.getInstance("RSASSA-PSS");
                pss.setParameter(new PSSParameterSpec("SHA-256", "MGF1", MGF1ParameterSpec.SHA256, 32, 1));
                yield pss;
            }
            case "ES256" -> Signature.getInstance("SHA256withECDSAinP1363Format");
            case "ES384" -> Signature.getInstance("SHA384withECDSAinP1363Format");
            case "EdDSA" -> Signature.getInstance("Ed25519");
            default -> throw new GeneralSecurityException("algorithm");
        };
    }
}
