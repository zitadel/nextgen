package com.zitadel.auth.ktor

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.guard.ZitadelGuard
import io.ktor.server.application.createRouteScopedPlugin
import io.ktor.server.routing.HttpMethodRouteSelector
import io.ktor.server.routing.Route
import io.ktor.util.AttributeKey

/**
 * The guard that one install of the plugin keeps on its route, so that the routes below it find it.
 */
private val GUARD = AttributeKey<ZitadelGuard>("com.zitadel.auth.guard")

/**
 * The configuration of [ZitadelGuardPlugin]. The [guard] is required: a route without one fails
 * when it is installed.
 */
class ZitadelGuardPluginConfig {
    /** The guard that decides about each call of the route that the plugin is installed on. */
    var guard: ZitadelGuard? = null
}

/**
 * Lets a call of a route go on only if the guard of the route does, and answers the refusal or the
 * redirect of the guard with its own status, headers and body. Install it in a route block, so that
 * it covers every method of the block and the routes below it. The guards of the routes around a
 * call run too, outermost first, and the handler runs only when all of them let the call through.
 * The caller of a call that goes on is read with [ZitadelKtor.principal] and [ZitadelKtor.session].
 *
 * Ktor runs only the nearest install of one plugin on a call, so the plugin walks the routes above
 * the nearest one to find the guards that they keep. Installing it in a method block, such as `get
 * { }`, covers only that method, so that another method of the same path would be open. The install
 * fails for that case.
 *
 * A guard that reads the body, such as an HTTP signature, sees the body of a signed request, and
 * the handler still receives it. A signed body over 1 MiB is answered with 413 before the guard
 * runs.
 */
val ZitadelGuardPlugin =
    createRouteScopedPlugin(
        name = "ZitadelGuard",
        createConfiguration = ::ZitadelGuardPluginConfig,
    ) {
        val guard = pluginConfig.guard ?: throw ZitadelAuthException.config("guard")
        val node = checkNotNull(route)
        check(node.selector !is HttpMethodRouteSelector) {
            "ZitadelGuardPlugin covers only one method when it is installed in a method block " +
                "such as get { }. Install it in the route block above the methods."
        }
        node.attributes.put(GUARD, guard)
        onCall { call ->
            for (one in guardsAbove(node)) {
                ZitadelKtor.check(call, one)?.let {
                    ZitadelKtor.answer(call, it)
                    return@onCall
                }
            }
        }
    }

/** The guards of [node] and of the routes above it, outermost first. */
private fun guardsAbove(node: Route): List<ZitadelGuard> {
    val guards = ArrayList<ZitadelGuard>()
    var current: Route? = node
    while (current != null) {
        current.attributes.getOrNull(GUARD)?.let { guards.add(0, it) }
        current = current.parent
    }
    return guards
}
