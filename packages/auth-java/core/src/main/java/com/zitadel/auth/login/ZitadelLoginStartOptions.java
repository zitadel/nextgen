package com.zitadel.auth.login;

import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.identifier.ZitadelIdpId;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import java.util.List;
import java.util.Map;

/** Every member may be null. */
public record ZitadelLoginStartOptions(String returnTo, List<ZitadelScope> scopes, ZitadelTeamId team,
        String loginHint, ZitadelIdpId idpHint, List<String> uiLocales, ZitadelPrompt prompt,
        ZitadelAssurance assurance, List<ZitadelResourceUrl> resources,
        Map<ZitadelResourceUrl, ZitadelProjectId> projects) {
    public static ZitadelLoginStartOptions none() {
        return to(null);
    }

    public static ZitadelLoginStartOptions to(String returnTo) {
        return builder().returnTo(returnTo).build();
    }

    public static Builder builder() {
        return new Builder();
    }

    /** The builder of the options. */
    public static final class Builder {
        private String returnTo;
        private List<ZitadelScope> scopes;
        private ZitadelTeamId team;
        private String loginHint;
        private ZitadelIdpId idpHint;
        private List<String> uiLocales;
        private ZitadelPrompt prompt;
        private ZitadelAssurance assurance;
        private List<ZitadelResourceUrl> resources;
        private Map<ZitadelResourceUrl, ZitadelProjectId> projects;

        public Builder returnTo(String value) { returnTo = value; return this; }
        public Builder scopes(List<ZitadelScope> value) { scopes = value; return this; }
        public Builder team(ZitadelTeamId value) { team = value; return this; }
        public Builder loginHint(String value) { loginHint = value; return this; }
        public Builder idpHint(ZitadelIdpId value) { idpHint = value; return this; }
        public Builder uiLocales(List<String> value) { uiLocales = value; return this; }
        public Builder prompt(ZitadelPrompt value) { prompt = value; return this; }
        public Builder assurance(ZitadelAssurance value) { assurance = value; return this; }
        public Builder resources(List<ZitadelResourceUrl> value) { resources = value; return this; }
        public Builder projects(Map<ZitadelResourceUrl, ZitadelProjectId> value) { projects = value; return this; }

        public ZitadelLoginStartOptions build() {
            return new ZitadelLoginStartOptions(returnTo, scopes, team, loginHint, idpHint, uiLocales, prompt,
                    assurance, resources, projects);
        }
    }
}
