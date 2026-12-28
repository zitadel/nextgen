package com.zitadel.auth.policy;

import java.util.List;

/** What the login of a user must prove. Members may be null. */
public record ZitadelLoginRule(Boolean mfa, Long maxAgeSeconds, List<String> acr) {
}
