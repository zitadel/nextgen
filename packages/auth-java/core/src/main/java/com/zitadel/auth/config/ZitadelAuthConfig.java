package com.zitadel.auth.config;

import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Urls;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;

/** The settings. Every member but the issuer may be null; {@link #check} fills the defaults. */
public record ZitadelAuthConfig(ZitadelIssuer issuer, ZitadelClientId clientId, ZitadelSecret clientSecret,
        String redirectUrl, List<ZitadelSecret> secrets, ZitadelLifetime lifetime, List<ZitadelScope> scopes,
        String defaultReturnTo, Long leewaySeconds, ZitadelProjectId projectId, ZitadelSecret projectSecret,
        String loginPath, ZitadelSignInOptions signIn, boolean trustForwardedHeaders, Duration proxyTimeout) {

    public static Builder builder() {
        return new Builder();
    }

    /** The builder of the settings. */
    public static final class Builder {
        private ZitadelIssuer issuer;
        private ZitadelClientId clientId;
        private ZitadelSecret clientSecret;
        private String redirectUrl;
        private List<ZitadelSecret> secrets;
        private ZitadelLifetime lifetime;
        private List<ZitadelScope> scopes;
        private String defaultReturnTo;
        private Long leewaySeconds;
        private ZitadelProjectId projectId;
        private ZitadelSecret projectSecret;
        private String loginPath;
        private ZitadelSignInOptions signIn;
        private boolean trustForwardedHeaders;
        private Duration proxyTimeout;

        public Builder issuer(String value) { issuer = ZitadelIssuer.of(value); return this; }
        public Builder clientId(String value) { clientId = ZitadelClientId.of(value); return this; }
        public Builder clientSecret(String value) { clientSecret = ZitadelSecret.of(value); return this; }
        public Builder redirectUrl(String value) { redirectUrl = value; return this; }
        public Builder secrets(String... values) {
            secrets = Arrays.stream(values).map(ZitadelSecret::of).toList();
            return this;
        }
        public Builder lifetime(long idleSeconds, long maxSeconds) {
            lifetime = new ZitadelLifetime(idleSeconds, maxSeconds);
            return this;
        }
        public Builder scopes(List<ZitadelScope> value) { scopes = value; return this; }
        public Builder defaultReturnTo(String value) { defaultReturnTo = value; return this; }
        public Builder leewaySeconds(long value) { leewaySeconds = value; return this; }
        public Builder projectId(String value) { projectId = ZitadelProjectId.of(value); return this; }
        public Builder projectSecret(String value) { projectSecret = ZitadelSecret.of(value); return this; }
        public Builder loginPath(String value) { loginPath = value; return this; }
        public Builder signIn(ZitadelSignInOptions value) { signIn = value; return this; }
        public Builder trustForwardedHeaders(boolean value) { trustForwardedHeaders = value; return this; }
        public Builder proxyTimeout(Duration value) { proxyTimeout = value; return this; }

        /** The settings, checked. */
        public ZitadelAuthConfig build() {
            return new ZitadelAuthConfig(issuer, clientId, clientSecret, redirectUrl, secrets, lifetime, scopes,
                    defaultReturnTo, leewaySeconds, projectId, projectSecret, loginPath, signIn, trustForwardedHeaders,
                    proxyTimeout).check();
        }
    }

    /** True for the hosted mode: a project ID and no client ID. */
    public boolean hosted() {
        return clientId == null && projectId != null;
    }

    /** The client ID, or {@code config_invalid} for the field {@code clientId} if there is none. */
    public ZitadelClientId requireClientId() {
        if (clientId == null) {
            throw ZitadelAuthException.config("clientId");
        }
        return clientId;
    }

    public long leeway() {
        return leewaySeconds == null ? 60 : leewaySeconds;
    }

    /** The settings with every default, or {@code config_invalid} with the name of the field. */
    public ZitadelAuthConfig check() {
        if (issuer == null) {
            throw ZitadelAuthException.config("issuer");
        }
        boolean hosted = hosted();
        if (hosted && projectSecret == null) {
            throw ZitadelAuthException.config("projectSecret");
        }
        if (clientId == null && !hosted && (clientSecret != null || redirectUrl != null || secrets != null
                || lifetime != null)) {
            throw ZitadelAuthException.config("clientId");
        }
        String path = loginPath == null || loginPath.isEmpty() ? "/login" : loginPath;
        if (!localPath(path)) {
            throw ZitadelAuthException.config("loginPath");
        }
        ZitadelSignInOptions options = signIn == null ? ZitadelSignInOptions.none() : signIn;
        options.check();
        Duration proxy = proxyTimeout == null ? Duration.ofSeconds(5) : proxyTimeout;
        if (proxy.isZero() || proxy.isNegative()) {
            throw ZitadelAuthException.config("proxyTimeout");
        }
        if (redirectUrl != null && !Urls.isSecure(redirectUrl)) {
            throw ZitadelAuthException.config("redirectUrl");
        }
        if (!hosted && (redirectUrl != null || secrets != null || lifetime != null)) {
            if (redirectUrl == null) {
                throw ZitadelAuthException.config("redirectUrl");
            }
            if (secrets == null || secrets.isEmpty()
                    || secrets.stream().anyMatch(s -> Bytes.utf8(s.reveal()).length < 32)) {
                throw ZitadelAuthException.config("secrets");
            }
            if (lifetime == null) {
                throw ZitadelAuthException.config("lifetime");
            }
            if (lifetime.idleSeconds() <= 0) {
                throw ZitadelAuthException.config("lifetime.idle");
            }
            if (lifetime.maxSeconds() <= 0 || lifetime.maxSeconds() < lifetime.idleSeconds()) {
                throw ZitadelAuthException.config("lifetime.max");
            }
        }
        if (defaultReturnTo != null && !defaultReturnTo.matches("(?s)^/(?![/\\\\]).*")) {
            throw ZitadelAuthException.config("defaultReturnTo");
        }
        if (leewaySeconds != null && (leewaySeconds < 0 || leewaySeconds > 300)) {
            throw ZitadelAuthException.config("leewaySeconds");
        }
        return new ZitadelAuthConfig(issuer, hosted ? null : clientId, clientSecret, redirectUrl, secrets, lifetime,
                scopes, defaultReturnTo == null ? "/" : defaultReturnTo, leeway(), projectId, projectSecret, path,
                options, trustForwardedHeaders, proxy);
    }

    /** True for a path of this site without dot segments, control characters or a backslash. */
    public static boolean localPath(String value) {
        if (value == null || !value.startsWith("/") || value.startsWith("//")
                || value.codePoints().anyMatch(c -> c == '\\' || c < 0x20 || c == 0x7f || (c >= 0xD800 && c <= 0xDFFF))) {
            return false;
        }
        String[] segments = value.split("[?#]", -1)[0].substring(1).split("/", -1);
        for (int i = 0; i < segments.length; i++) {
            String read = segments[i].replaceAll("(?i)%2e", ".");
            if (read.equals(".") || read.equals("..") || (read.isEmpty() && i != segments.length - 1)) {
                return false;
            }
        }
        return true;
    }

    /** Reads the {@code ZITADEL_*} variables. A missing or wrong one is named in the error. */
    public static ZitadelAuthConfig fromEnv(Map<String, String> env) {
        Env read = new Env(env);
        if (!read.set("ZITADEL_CLIENT_ID") && read.set("ZITADEL_PROJECT_ID")) {
            String address = read.required("ZITADEL_URL");
            return builder().issuer(address).projectId(read.required("ZITADEL_PROJECT_ID"))
                    .projectSecret(read.required("ZITADEL_PROJECT_SECRET")).build();
        }
        Builder builder = builder().issuer(read.required("ZITADEL_ISSUER"));
        if (env.get("ZITADEL_CLIENT_ID") != null) {
            builder.clientId(read.required("ZITADEL_CLIENT_ID"));
        }
        if (env.get("ZITADEL_CLIENT_SECRET") != null) {
            builder.clientSecret(read.required("ZITADEL_CLIENT_SECRET"));
        }
        if (List.of("ZITADEL_REDIRECT_URL", "ZITADEL_SECRET", "ZITADEL_SESSION_IDLE", "ZITADEL_SESSION_MAX").stream()
                .anyMatch(name -> env.get(name) != null)) {
            builder.redirectUrl(read.required("ZITADEL_REDIRECT_URL"));
            List<String> parts = new ArrayList<>();
            for (String part : read.required("ZITADEL_SECRET").split(",", -1)) {
                if (part.strip().isEmpty()) {
                    throw ZitadelAuthException.config("ZITADEL_SECRET");
                }
                parts.add(part.strip());
            }
            builder.secrets(parts.toArray(String[]::new))
                    .lifetime(read.seconds("ZITADEL_SESSION_IDLE"), read.seconds("ZITADEL_SESSION_MAX"));
        }
        return builder.build();
    }

    private record Env(Map<String, String> env) {
        boolean set(String name) {
            String value = env.get(name);
            return value != null && !value.isEmpty();
        }

        String required(String name) {
            if (!set(name)) {
                throw ZitadelAuthException.config(name);
            }
            return env.get(name);
        }

        long seconds(String name) {
            String value = required(name);
            if (!value.matches("[1-9][0-9]{0,11}")) {
                throw ZitadelAuthException.config(name);
            }
            return Long.parseLong(value);
        }
    }
}
