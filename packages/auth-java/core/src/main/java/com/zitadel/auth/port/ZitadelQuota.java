package com.zitadel.auth.port;

/** Who a key counts against, and how many keys that owner can hold. */
public record ZitadelQuota(String owner, int limit) {
}
