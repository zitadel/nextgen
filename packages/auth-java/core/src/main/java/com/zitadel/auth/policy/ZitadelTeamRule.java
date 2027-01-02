package com.zitadel.auth.policy;

/** The team a tool needs. Members may be null. */
public record ZitadelTeamRule(Boolean required, String argument) {
}
