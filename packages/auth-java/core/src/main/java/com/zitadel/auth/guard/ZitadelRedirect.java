package com.zitadel.auth.guard;

import java.util.List;

public record ZitadelRedirect(String location, List<String> cookies) implements ZitadelGuardResult {
    @Override
    public String kind() {
        return "redirect";
    }
}
