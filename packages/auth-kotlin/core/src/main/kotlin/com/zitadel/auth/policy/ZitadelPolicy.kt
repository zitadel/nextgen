package com.zitadel.auth.policy

import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Json
import java.math.BigDecimal
import java.math.BigInteger

/**
 * Who may use a tool, prompt or resource, written into its `_meta`. Each member may be null, and a
 * null member means that the rule does not check it. [isPublic] lets anyone call it, [scopes] and
 * [roles] must all be held, [callers] lists the kinds of caller, [team] and [login] check the team
 * and the login, [proof] asks for a DPoP proof, [visibleToEveryone] shows it in lists to anyone,
 * and [coaz] maps the call to questions for a decision point. A wrong rule is a configuration
 * error.
 */
data class ZitadelPolicy(
    val isPublic: Boolean?,
    val scopes: List<String>?,
    val roles: List<String>?,
    val callers: List<ZitadelPrincipalKind>?,
    val team: ZitadelTeamRule?,
    val login: ZitadelLoginRule?,
    val proof: ZitadelProof?,
    val visibleToEveryone: Boolean?,
    val coaz: List<ZitadelCoazEvaluation>?,
) {
    /**
     * The rule as the `_meta` of a tool, prompt or resource. A wrong rule is a configuration error.
     */
    fun toMeta(): Map<String, Any> {
        val access: Map<String, Any> =
            Json.of(
                "public",
                isPublic,
                "scopes",
                scopes,
                "roles",
                roles,
                "callers",
                callers?.map { it.wire() },
                "team",
                team?.let { Json.of("required", it.required, "argument", it.argument) },
                "login",
                login?.let {
                    Json.of("mfa", it.mfa, "maxAgeSeconds", it.maxAgeSeconds, "acr", it.acr)
                },
                "visibleToEveryone",
                visibleToEveryone,
                "proof",
                if (proof == null) null else "dpop",
            )
        val meta = LinkedHashMap<String, Any>()
        if (access.isNotEmpty()) {
            parse(access)
            meta[ACCESS_KEY] = access
        }
        val mapping = coaz
        if (mapping != null && mapping.isNotEmpty()) {
            val caller: Map<String, Any> = mapOf("type" to "identity", "id" to "\$token.sub")
            val questions = ArrayList<Map<String, Any>>()
            for (one in mapping) {
                val question = one.toMap()
                Coaz.check(question)
                questions.add(question)
            }
            if (questions.size == 1) {
                val one = LinkedHashMap<String, Any>(questions[0])
                one["subject"] = caller
                meta[COAZ_KEY] = mapOf("evaluation" to one)
            } else {
                meta[COAZ_KEY] = mapOf("subject" to caller, "evaluations" to questions)
            }
        }
        return meta
    }

    /** Builds a rule one member at a time. Each member has the name of the rule member it sets. */
    class Builder {
        private var publicRule: Boolean? = null
        private var scopeNames: List<String>? = null
        private var roleNames: List<String>? = null
        private var callerKinds: List<ZitadelPrincipalKind>? = null
        private var teamRule: ZitadelTeamRule? = null
        private var loginRule: ZitadelLoginRule? = null
        private var proofRule: ZitadelProof? = null
        private var everyoneRule: Boolean? = null
        private var mappings: List<ZitadelCoazEvaluation>? = null

        /** Sets whether anyone may call it. */
        fun isPublic(value: Boolean): Builder {
            publicRule = value
            return this
        }

        /** Sets the scopes that must all be held. */
        fun scopes(vararg value: String): Builder {
            scopeNames = value.toList()
            return this
        }

        /** Sets the roles that must all be held. */
        fun roles(vararg value: String): Builder {
            roleNames = value.toList()
            return this
        }

        /** Sets the kinds of caller that may call it. */
        fun callers(vararg value: ZitadelPrincipalKind): Builder {
            callerKinds = value.toList()
            return this
        }

        /** Sets the team rule. */
        fun team(value: ZitadelTeamRule?): Builder {
            teamRule = value
            return this
        }

        /** Sets the login rule. */
        fun login(value: ZitadelLoginRule?): Builder {
            loginRule = value
            return this
        }

        /** Sets the proof that the caller must give. */
        fun proof(value: ZitadelProof?): Builder {
            proofRule = value
            return this
        }

        /** Sets whether the entry is shown in lists to anyone. */
        fun visibleToEveryone(value: Boolean): Builder {
            everyoneRule = value
            return this
        }

        /** Sets the COAZ questions of the rule. */
        fun coaz(vararg value: ZitadelCoazEvaluation): Builder {
            mappings = value.toList()
            return this
        }

        /** Builds the rule. */
        fun build(): ZitadelPolicy =
            ZitadelPolicy(
                publicRule,
                scopeNames,
                roleNames,
                callerKinds,
                teamRule,
                loginRule,
                proofRule,
                everyoneRule,
                mappings,
            )

        /** The `_meta` of the rule that this builder makes. */
        fun meta(): Map<String, Any> = build().toMeta()
    }

    /** The companion of the rules, with the keys of `_meta` and the rule readers. */
    companion object {
        /** The key of the access rule in `_meta`. */
        const val ACCESS_KEY = "com.zitadel/access"

        /** The key of the COAZ mapping in `_meta`. */
        const val COAZ_KEY = "net.openid.authzen/coaz-mcp"

        private val BOOL: (Any?) -> Boolean = { it is Boolean }

        private val NAMES: (Any?) -> Boolean = { v ->
            v is List<*> && v.all { it is String && it.isNotEmpty() }
        }

        private val LOGIN: Map<String, (Any?) -> Boolean> =
            mapOf(
                "mfa" to BOOL,
                "maxAgeSeconds" to { v: Any? -> positiveWhole(v) },
                "acr" to NAMES,
            )

        private val TEAM: Map<String, (Any?) -> Boolean> =
            mapOf(
                "required" to BOOL,
                "argument" to { v: Any? -> v is String && v.isNotEmpty() },
            )

        private val ACCESS: Map<String, (Any?) -> Boolean> =
            mapOf(
                "public" to BOOL,
                "scopes" to NAMES,
                "roles" to NAMES,
                "callers" to
                    { v: Any? ->
                        v is List<*> && v.isNotEmpty() && v.all { it == "user" || it == "service" }
                    },
                "team" to { v: Any? -> shape(v, TEAM) },
                "login" to { v: Any? -> shape(v, LOGIN) },
                "visibleToEveryone" to BOOL,
                "proof" to { v: Any? -> v == "dpop" },
            )

        /** A builder of a rule. */
        fun builder(): Builder = Builder()

        /** The `_meta` of a rule that requires any of the roles [names], all of them. */
        fun ofRoles(vararg names: String): Map<String, Any> = builder().roles(*names).meta()

        /** The `_meta` of a rule that requires the scopes [names], all of them. */
        fun ofScopes(vararg names: String): Map<String, Any> = builder().scopes(*names).meta()

        /** The expression that reads an argument of the call. */
        fun arg(name: String): String = "\$params.arguments.$name"

        /**
         * The `_meta` of a rule with one COAZ question about the resource [id] of [resourceType].
         */
        fun coazOf(action: String, resourceType: String, id: String): Map<String, Any> =
            builder()
                .coaz(ZitadelCoazEvaluation(action, ZitadelCoazResource(resourceType, id), null))
                .meta()

        /**
         * Reads an access rule of `_meta`. A value that is not a rule of the shape above is a
         * configuration error, and a public rule has no other member.
         */
        fun parse(value: Any?): ZitadelPolicy {
            if (!shape(value, ACCESS)) {
                throw ZitadelAuthException.config("access")
            }
            val map = Json.map(value)
            if (map["public"] == true && map.size != 1) {
                throw ZitadelAuthException.config("access")
            }
            val team = map["team"]?.let { Json.map(it) }
            val login = map["login"]?.let { Json.map(it) }
            return ZitadelPolicy(
                isPublic = map["public"] as? Boolean,
                scopes = map["scopes"]?.let { Json.texts(it) },
                roles = map["roles"]?.let { Json.texts(it) },
                callers =
                    map["callers"]?.let { callers ->
                        Json.texts(callers).map { c ->
                            if (c == "user") ZitadelPrincipalKind.USER
                            else ZitadelPrincipalKind.SERVICE
                        }
                    },
                team =
                    team?.let {
                        ZitadelTeamRule(it["required"] as? Boolean, it["argument"] as? String)
                    },
                login =
                    login?.let {
                        ZitadelLoginRule(
                            it["mfa"] as? Boolean,
                            (it["maxAgeSeconds"] as? Number)?.toLong(),
                            it["acr"]?.let { acr -> Json.texts(acr) },
                        )
                    },
                proof = if (map["proof"] == null) null else ZitadelProof.DPOP,
                visibleToEveryone = map["visibleToEveryone"] as? Boolean,
                coaz = null,
            )
        }

        private fun shape(value: Any?, fields: Map<String, (Any?) -> Boolean>): Boolean {
            if (value !is Map<*, *>) {
                return false
            }
            return value.entries.all { entry ->
                val key = entry.key as? String
                val predicate = if (key == null) null else fields[key]
                predicate != null && predicate(entry.value)
            }
        }

        private fun positiveWhole(value: Any?): Boolean =
            when (value) {
                is Long -> value > 0
                is Int -> value > 0
                is BigInteger -> value.signum() > 0
                is BigDecimal -> value.signum() > 0 && value.stripTrailingZeros().scale() <= 0
                is Double -> value == Math.rint(value) && value > 0
                else -> false
            }
    }
}
