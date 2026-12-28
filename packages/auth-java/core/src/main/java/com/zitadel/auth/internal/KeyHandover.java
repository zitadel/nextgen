package com.zitadel.auth.internal;

import java.util.function.BiConsumer;

/** Gives the library access to what a key set keeps from users. */
public final class KeyHandover {
    private static volatile BiConsumer<Object, Object> action;

    private KeyHandover() {
    }

    public static void register(BiConsumer<Object, Object> handover) {
        action = handover;
    }

    /** Gives the key set of a new address the keys of the old one, as stale keys. */
    public static void takeOver(Object from, Object to) {
        action.accept(from, to);
    }
}
