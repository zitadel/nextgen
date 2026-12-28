package com.zitadel.auth.internal;

/** A guard of another package that belongs to one instance and shares its caller. */
public interface ZitadelOwned {
    /** What the guards of the instance have in common, or null. */
    Object owner();
}
