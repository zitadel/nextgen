package com.zitadel.auth.failure;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** A {@code WWW-Authenticate} challenge, RFC 6750 and RFC 9470. Every field but the scheme may be null. */
public record ZitadelChallenge(String scheme, String realm, String error, String errorDescription, List<String> scope,
        List<String> acrValues, Long maxAgeSeconds, String resourceMetadata, List<String> algs) {

    // Every part after the name is optional, so a match never fails and never starts
    // again inside the same text: a hostile header costs one pass.
    private static final Pattern PARAMETER = Pattern.compile(
            "([A-Za-z0-9_.-]++)(?:\\s*+(=)\\s*+(?:\"([^\"\\\\]*+(?:\\\\.[^\"\\\\]*+)*+)(\"?)|([^\\s,\"]*+)))?");
    private static final Pattern SCHEME = Pattern.compile("^\\s*+(\\S++)\\s*+(.*)$", Pattern.DOTALL);

    public ZitadelChallenge {
        scheme = scheme == null ? "Bearer" : scheme;
        scope = scope == null ? null : List.copyOf(scope);
        acrValues = acrValues == null ? null : List.copyOf(acrValues);
        algs = algs == null ? null : List.copyOf(algs);
    }

    public static Builder builder() {
        return new Builder();
    }

    /** The builder of a challenge. */
    public static final class Builder {
        private String scheme;
        private String realm;
        private String error;
        private String errorDescription;
        private List<String> scope;
        private List<String> acrValues;
        private Long maxAgeSeconds;
        private String resourceMetadata;
        private List<String> algs;

        public Builder scheme(String value) { scheme = value; return this; }
        public Builder realm(String value) { realm = value; return this; }
        public Builder error(String value) { error = value; return this; }
        public Builder errorDescription(String value) { errorDescription = value; return this; }
        public Builder scope(List<String> value) { scope = value; return this; }
        public Builder acrValues(List<String> value) { acrValues = value; return this; }
        public Builder maxAgeSeconds(Long value) { maxAgeSeconds = value; return this; }
        public Builder resourceMetadata(String value) { resourceMetadata = value; return this; }
        public Builder algs(List<String> value) { algs = value; return this; }

        public ZitadelChallenge build() {
            return new ZitadelChallenge(scheme, realm, error, errorDescription, scope, acrValues, maxAgeSeconds,
                    resourceMetadata, algs);
        }
    }

    /** The first Bearer or DPoP challenge of the header values, or null. */
    public static ZitadelChallenge parse(String... headers) {
        for (String header : headers) {
            Matcher start = SCHEME.matcher(header);
            if (!start.matches() || !(start.group(1).equalsIgnoreCase("bearer") || start.group(1).equalsIgnoreCase("dpop"))) {
                continue;
            }
            Map<String, String> found = new HashMap<>();
            Matcher match = PARAMETER.matcher(start.group(2));
            while (match.find()) {
                if (match.group(2) == null) {
                    continue;
                }
                // A quoted value that never ends is no value.
                String value = "\"".equals(match.group(4)) ? match.group(3).replaceAll("\\\\(.)", "$1")
                        : match.group(5) == null ? "" : match.group(5);
                found.put(match.group(1).toLowerCase(java.util.Locale.ROOT), value);
            }
            String age = found.get("max_age");
            Long maxAge = null;
            if (age != null && age.matches("\\d{1,18}")) {
                maxAge = Long.parseLong(age);
            }
            return new ZitadelChallenge(start.group(1), found.get("realm"), found.get("error"),
                    found.get("error_description"), words(found.get("scope")), words(found.get("acr_values")), maxAge,
                    found.get("resource_metadata"), words(found.get("algs")));
        }
        return null;
    }

    private static List<String> words(String value) {
        return value == null ? null : Arrays.stream(value.split("\\s+")).filter(s -> !s.isEmpty()).toList();
    }

    @Override
    public String toString() {
        List<String> list = new ArrayList<>();
        add(list, "realm", realm);
        add(list, "error", error);
        add(list, "error_description", errorDescription);
        add(list, "scope", scope == null ? null : String.join(" ", scope));
        add(list, "acr_values", acrValues == null ? null : String.join(" ", acrValues));
        add(list, "max_age", maxAgeSeconds == null ? null : maxAgeSeconds.toString());
        add(list, "resource_metadata", resourceMetadata);
        add(list, "algs", algs == null ? null : String.join(" ", algs));
        return list.isEmpty() ? scheme : scheme + " " + String.join(", ", list);
    }

    private static void add(List<String> list, String name, String value) {
        if (value == null || value.isEmpty()) {
            return;
        }
        // RFC 9470 writes max_age without quotes. A line break would end the header.
        list.add(name.equals("max_age") ? name + "=" + value
                : name + "=\"" + value.replaceAll("[\r\n\u0000]", "").replaceAll("([\"\\\\])", "\\\\$1") + "\"");
    }
}
