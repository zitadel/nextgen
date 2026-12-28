package com.zitadel.auth.token;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.grant.ZitadelGrant;
import com.zitadel.auth.grant.ZitadelTokenClient;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.proof.ZitadelProofSender;
import java.time.Instant;
import java.util.Map;
import java.util.function.Supplier;

/** A token for the application itself, cached until 30 seconds before it expires. */
public final class ZitadelServiceTokenSource implements ZitadelTokenSource {
    private final ZitadelTokenClient client;
    private final ZitadelServices services;
    private final ZitadelSealer sealer;
    private final ZitadelGrant grant;
    private final Supplier<String> id;
    private final ZitadelProofSender proof;
    private ZitadelAccessToken held;
    private long until;
    ZitadelRevocations revocations = new ZitadelRevocations();

    /** {@code sealer} (no shared cache), {@code proof} may be null. {@code id} names the caller in the cache key. */
    public ZitadelServiceTokenSource(ZitadelTokenClient client, ZitadelServices services, ZitadelSealer sealer,
            ZitadelGrant grant, Supplier<String> id, ZitadelProofSender proof) {
        this.client = client;
        this.services = services;
        this.sealer = sealer;
        this.grant = grant;
        this.id = id;
        this.proof = proof;
    }

    @Override
    public ZitadelProofSender proof() {
        return proof;
    }

    @Override
    public synchronized ZitadelAccessToken token() {
        long now = services.clock().now().toEpochMilli();
        if (held != null && until > now && !revocations.tokens.contains(held.reveal())) {
            return held;
        }
        String key = sealer == null ? null : "zitadel:token:" + Bytes.sha256Url(id.get());
        if (key != null) {
            revocations.keys.add(key);
        }
        String sealed = key == null ? null : services.cache().get(key);
        String plain = sealed == null ? null : sealer.open("service-token", sealed);
        if (plain != null) {
            Map<String, Object> cached = Json.object(plain);
            long end = Instant.parse((String) cached.get("Expires")).toEpochMilli() - 30_000;
            if (end > now && !revocations.tokens.contains((String) cached.get("Token"))) {
                held = ZitadelAccessToken.of((String) cached.get("Token"));
                until = end;
                return held;
            }
        }
        ZitadelTokenSet set = client.request(grant);
        until = (set.expiresAt() == null ? now + 60_000 : set.expiresAt().toEpochMilli()) - 30_000;
        held = set.accessToken();
        long life = Math.floorDiv(until - now, 1000);
        if (key != null && set.expiresAt() != null && life > 0) {
            services.cache().put(key, sealer.seal("service-token", Json.write(
                    Json.of("Token", held.reveal(), "Expires", set.expiresAt().toString()))), life);
            if (revocations.tokens.contains(held.reveal())) {
                ZitadelRevocations.forget(services, sealer, key, held.reveal());
            }
        }
        return held;
    }
}
