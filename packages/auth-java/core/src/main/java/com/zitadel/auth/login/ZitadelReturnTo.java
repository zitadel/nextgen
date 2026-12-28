package com.zitadel.auth.login;

import com.zitadel.auth.internal.Urls;
import java.net.URI;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;

/** Keeps a return address on this site. */
public final class ZitadelReturnTo {
    private ZitadelReturnTo() {
    }

    /** The path, query and fragment of {@code value}, or {@code fallback}. */
    public static String resolve(String value, String redirectUrl, String fallback) {
        if (value == null || value.isEmpty() || !value.equals(value.strip())
                || value.chars().anyMatch(c -> c < 0x20 || c == 0x7f || c == '\\')) {
            return fallback;
        }
        if (!value.startsWith("/") && !value.matches("(?i)^https?://.*")) {
            return fallback;
        }
        try {
            URI base = URI.create(redirectUrl);
            String encoded = encode(value);
            URI url;
            if (encoded.startsWith("//")) {
                url = URI.create(base.getScheme() + ":" + encoded);
            } else if (encoded.startsWith("/")) {
                url = URI.create(Urls.origin(base) + encoded);
            } else {
                url = URI.create(encoded);
            }
            if (url.getHost() == null || !Urls.origin(url).equals(Urls.origin(base)) || url.getRawUserInfo() != null) {
                return fallback;
            }
            if (url.getRawPath().startsWith("//")) {
                return fallback;
            }
            url = url.normalize();
            String path = Urls.path(url);
            String decoded = java.net.URLDecoder.decode(path.replace("+", "%2B"), StandardCharsets.UTF_8);
            if (decoded.startsWith("//") || decoded.startsWith("/\\") || path.startsWith("//")) {
                return fallback;
            }
            return path + (url.getRawQuery() == null ? "" : "?" + url.getRawQuery())
                    + (url.getRawFragment() == null ? "" : "#" + url.getRawFragment());
        } catch (IllegalArgumentException e) {
            return fallback;
        }
    }

    /** Percent-encodes what a URI may not hold and keeps what is already encoded. */
    private static String encode(String value) {
        StringBuilder out = new StringBuilder();
        value.codePoints().forEach(c -> {
            boolean allowed = c < 128 && " \"<>`{}|^".indexOf(c) < 0;
            if (allowed) {
                out.append((char) c);
            } else {
                out.append(URLEncoder.encode(new String(Character.toChars(c)), StandardCharsets.UTF_8)
                        .replace("+", "%20"));
            }
        });
        return out.toString();
    }
}
