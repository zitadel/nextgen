package com.zitadel.auth.auth;

import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelCredential;
import com.zitadel.auth.credential.ZitadelPublicCredential;
import com.zitadel.auth.credential.ZitadelSecretCredential;
import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.port.ZitadelServices;

/** What is built from the settings. {@code credential} is null without a client ID. */
public record ZitadelParts(ZitadelServices services, ZitadelDialect dialect, ZitadelCredential credential) {
    public static ZitadelParts create(ZitadelAuthConfig config, ZitadelAuthOptions options) {
        if (config.clientSecret() != null && options.credential() != null) {
            throw ZitadelAuthException.config("clientSecret, credential");
        }
        ZitadelServices.Builder services = ZitadelServices.builder();
        if (options.http() != null) {
            services.http(options.http());
        }
        if (options.clock() != null) {
            services.clock(options.clock());
        }
        if (options.random() != null) {
            services.random(options.random());
        }
        if (options.cache() != null) {
            services.cache(options.cache());
        }
        if (options.locker() != null) {
            services.locker(options.locker());
        }
        if (options.timeout() != null) {
            services.timeout(options.timeout());
        }
        if (options.telemetry() != null) {
            services.telemetry(options.telemetry());
        }
        ZitadelCredential credential = options.credential();
        ZitadelClientId id = config.clientId();
        if (credential == null && (id != null || config.projectId() != null)) {
            // The hosted mode has no client; the token endpoint then refuses a request.
            ZitadelClientId name = id != null ? id : ZitadelClientId.of(config.projectId().value());
            credential = config.clientSecret() != null ? new ZitadelSecretCredential(name, config.clientSecret())
                    : new ZitadelPublicCredential(name);
        }
        return new ZitadelParts(services.build(),
                options.dialect() != null ? options.dialect() : new ZitadelV4Dialect(), credential);
    }
}
