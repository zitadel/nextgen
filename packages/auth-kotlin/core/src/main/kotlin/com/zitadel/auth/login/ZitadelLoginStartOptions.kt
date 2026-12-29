package com.zitadel.auth.login

import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.identifier.ZitadelIdpId
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelTeamId

/**
 * What a login asks the server for. Every member may be null, so a login with no options is [none],
 * and [to] starts a login that returns to the given path. [builder] sets each member by its name.
 * The [returnTo] path is kept only when it stays on this site; any other value falls back to the
 * default.
 */
data class ZitadelLoginStartOptions(
    val returnTo: String?,
    val scopes: List<ZitadelScope>?,
    val team: ZitadelTeamId?,
    val loginHint: String?,
    val idpHint: ZitadelIdpId?,
    val uiLocales: List<String>?,
    val prompt: ZitadelPrompt?,
    val assurance: ZitadelAssurance?,
    val resources: List<ZitadelResourceUrl>?,
    val projects: Map<ZitadelResourceUrl, ZitadelProjectId>?,
) {
    /** The builder of the options, with each member set to null until it is named. */
    class Builder {
        private var returnTo: String? = null
        private var scopes: List<ZitadelScope>? = null
        private var team: ZitadelTeamId? = null
        private var loginHint: String? = null
        private var idpHint: ZitadelIdpId? = null
        private var uiLocales: List<String>? = null
        private var prompt: ZitadelPrompt? = null
        private var assurance: ZitadelAssurance? = null
        private var resources: List<ZitadelResourceUrl>? = null
        private var projects: Map<ZitadelResourceUrl, ZitadelProjectId>? = null

        /** Sets the path to return to after the login. */
        fun returnTo(value: String?): Builder = apply { returnTo = value }

        /** Sets the scopes that the login adds to the defaults. */
        fun scopes(value: List<ZitadelScope>?): Builder = apply { scopes = value }

        /** Sets the team that the login must be for. */
        fun team(value: ZitadelTeamId?): Builder = apply { team = value }

        /** Sets the login name that the server shows in its form. */
        fun loginHint(value: String?): Builder = apply { loginHint = value }

        /** Sets the identity provider that the server should use. */
        fun idpHint(value: ZitadelIdpId?): Builder = apply { idpHint = value }

        /** Sets the languages that the server should use for its pages. */
        fun uiLocales(value: List<String>?): Builder = apply { uiLocales = value }

        /** Sets the prompt that the server shows. */
        fun prompt(value: ZitadelPrompt?): Builder = apply { prompt = value }

        /** Sets the assurance that the login must meet. */
        fun assurance(value: ZitadelAssurance?): Builder = apply { assurance = value }

        /** Sets the protected resources that the tokens are for. */
        fun resources(value: List<ZitadelResourceUrl>?): Builder = apply { resources = value }

        /** Sets the project of each resource that the login names. */
        fun projects(value: Map<ZitadelResourceUrl, ZitadelProjectId>?): Builder = apply {
            projects = value
        }

        /** The options with every member that was set. */
        fun build(): ZitadelLoginStartOptions =
            ZitadelLoginStartOptions(
                returnTo,
                scopes,
                team,
                loginHint,
                idpHint,
                uiLocales,
                prompt,
                assurance,
                resources,
                projects,
            )
    }

    companion object {
        /** The options of a login with no member set. */
        fun none(): ZitadelLoginStartOptions = to(null)

        /** The options of a login that returns to the given path after it finishes. */
        fun to(returnTo: String?): ZitadelLoginStartOptions = builder().returnTo(returnTo).build()

        /** A new builder with every member null. */
        fun builder(): Builder = Builder()
    }
}
