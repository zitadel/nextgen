package com.zitadel.auth.proof;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.Base64;
import java.util.List;
import java.util.Locale;

/** The parts of RFC 9421 that the sender and the checker share. */
final class Signatures {
    static final int MAX_BODY = 1 << 20;
    static final List<String> WITH_BODY = List.of("POST", "PUT", "PATCH");

    private Signatures() {
    }

    static ZitadelAuthException invalid() {
        return ZitadelAuthException.standard(ZitadelErrorCode.PROOF_INVALID, "RFC 9421", null);
    }

    static String contentDigest(byte[] data) {
        return "sha-256=:" + Base64.getEncoder().encodeToString(Bytes.sha256(data)) + ":";
    }

    private static String component(ZitadelHttpRequest request, String name) {
        return switch (name) {
            case "@method" -> request.method();
            case "@authority" -> Urls.host(request.url());
            case "@path" -> Urls.path(request.url());
            case "@query" -> "?" + (request.url().getRawQuery() == null ? "" : request.url().getRawQuery());
            default -> {
                String value = name.startsWith("@") ? null : request.header(name);
                yield value == null ? null : value.strip();
            }
        };
    }

    /** The signed data, or null if a component is missing or it is too long. */
    static byte[] base(ZitadelHttpRequest request, List<String> names, String params) {
        StringBuilder text = new StringBuilder();
        for (String name : names) {
            String value = component(request, name.toLowerCase(Locale.ROOT));
            if (value == null) {
                return null;
            }
            text.append(Json.write(name)).append(": ").append(value).append('\n');
            if (text.length() > 64 << 10) {
                return null;
            }
        }
        byte[] out = Bytes.utf8(text.append("\"@signature-params\": ").append(params).toString());
        return out.length > 64 << 10 ? null : out;
    }
}
