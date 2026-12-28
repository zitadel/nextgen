package com.zitadel.auth.login;

import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelCookie;
import java.util.ArrayList;
import java.util.List;

/** The logins in progress, sealed in a cookie. */
public final class ZitadelAttemptCookie {
    static final long SECONDS = 600;
    private static final String NAME = "zitadel-attempt";
    private final ZitadelSealer sealer;
    private final ZitadelClock clock;
    private final boolean secure;

    public ZitadelAttemptCookie(ZitadelSealer sealer, ZitadelClock clock, boolean secure) {
        this.sealer = sealer;
        this.clock = clock;
        this.secure = secure;
    }

    public List<ZitadelLoginAttempt> read(ZitadelHttpRequest request) {
        String value = request.cookie(ZitadelCookie.name(NAME, secure));
        String plain = value == null ? null : sealer.open("attempt", value);
        if (plain == null) {
            return List.of();
        }
        double now = clock.now().toEpochMilli() / 1000.0;
        return Json.list(Json.parse(plain)).stream().map(o -> ZitadelLoginAttempt.fromWire(Json.map(o)))
                .filter(a -> now < a.createdAt() + SECONDS).toList();
    }

    /** The {@code Set-Cookie} value; old attempts are dropped to fit. */
    public String write(List<ZitadelLoginAttempt> attempts) {
        String name = ZitadelCookie.name(NAME, secure);
        List<ZitadelLoginAttempt> list = new ArrayList<>(
                attempts.subList(Math.max(0, attempts.size() - 5), attempts.size()));
        while (!list.isEmpty()) {
            String value = sealer.seal("attempt",
                    Json.write(list.stream().map(ZitadelLoginAttempt::toWire).toList()));
            if (value.length() <= 4000) {
                return ZitadelCookie.set(name, value, SECONDS, secure);
            }
            list.remove(0);
        }
        return ZitadelCookie.set(name, "", 0L, secure);
    }
}
