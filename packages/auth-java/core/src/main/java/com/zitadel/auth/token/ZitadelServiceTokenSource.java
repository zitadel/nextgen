package com.zitadel.auth.token;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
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
import java.util.concurrent.ExecutionException;
import java.util.concurrent.FutureTask;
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
    private FutureTask<ZitadelAccessToken> flight;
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
    public ZitadelAccessToken token() {
        FutureTask<ZitadelAccessToken> fetch;
        synchronized (this) {
            long now = services.clock().now().toEpochMilli();
            if (held != null && until > now && !revocations.has(held.reveal())) {
                return held;
            }
            if (flight == null || flight.isDone()) {
                flight = new FutureTask<>(this::fetch);
                Thread.ofVirtual().start(flight);
            }
            fetch = flight;
        }
        try {
            return fetch.get();
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e);
        } catch (ExecutionException e) {
            if (e.getCause() instanceof ZitadelAuthException failed) {
                throw failed;
            }
            if (e.getCause() instanceof RuntimeException failed) {
                throw failed;
            }
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e.getCause());
        }
    }

    // Runs on its own thread, so that a caller that gives up does not cancel it for the others.
    private ZitadelAccessToken fetch() {
        long now = services.clock().now().toEpochMilli();
        String key = sealer == null ? null : "zitadel:token:" + Bytes.sha256Url(id.get());
        if (key != null) {
            revocations.keys.add(key);
        }
        String sealed = key == null ? null : services.cache().get(key);
        String plain = sealed == null ? null : sealer.open("service-token", sealed);
        if (plain != null) {
            Map<String, Object> cached = Json.object(plain);
            long end = Instant.parse((String) cached.get("Expires")).toEpochMilli() - 30_000;
            if (end > now && !revocations.has((String) cached.get("Token"))) {
                return store(ZitadelAccessToken.of((String) cached.get("Token")), end);
            }
        }
        ZitadelTokenSet set = client.request(grant);
        long end = (set.expiresAt() == null ? now + 60_000 : set.expiresAt().toEpochMilli()) - 30_000;
        ZitadelAccessToken token = store(set.accessToken(), end);
        long life = Math.floorDiv(end - now, 1000);
        if (key != null && set.expiresAt() != null && life > 0) {
            services.cache().put(key, sealer.seal("service-token", Json.write(
                    Json.of("Token", token.reveal(), "Expires", set.expiresAt().toString()))), life);
            if (revocations.has(token.reveal())) {
                ZitadelRevocations.forget(services, sealer, key, token.reveal());
            }
        }
        return token;
    }

    private synchronized ZitadelAccessToken store(ZitadelAccessToken token, long end) {
        held = token;
        until = end;
        return token;
    }
}
