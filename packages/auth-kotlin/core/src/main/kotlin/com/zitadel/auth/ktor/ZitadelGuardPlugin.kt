package com.zitadel.auth.ktor

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.guard.ZitadelGuardContext
import com.zitadel.auth.guard.ZitadelGuardResult
import com.zitadel.auth.guard.ZitadelProceed
import com.zitadel.auth.guard.ZitadelRedirect
import com.zitadel.auth.guard.ZitadelRefuse
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import io.ktor.http.HttpHeaders
import io.ktor.server.application.ApplicationCall
import io.ktor.server.application.PipelineCall
import io.ktor.server.application.createRouteScopedPlugin
import io.ktor.server.routing.RoutingNode
import io.ktor.util.AttributeKey
import java.util.Collections
import java.util.IdentityHashMap
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/** The largest signed body that the guards read, in bytes. */
private const val SIGNED_BODY = 1024 * 1024

/** The guards that one call has already run, so that each runs once per call. */
private val EVALUATED =
    AttributeKey<MutableSet<ZitadelGuardPluginConfig>>("com.zitadel.auth.evaluated")

/** Every guard that the installs of the plugin registered in the application. */
private val ROUTES = AttributeKey<MutableList<RegisteredGuard>>("com.zitadel.auth.routes")

/**
 * A guard of one install of [ZitadelGuardPlugin], with the path of the route it was installed on.
 * Its path decides which calls it covers, so a call runs the guards of the routes around it.
 */
private class RegisteredGuard(val path: String, val config: ZitadelGuardPluginConfig)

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
 * it covers the routes below that block. Every guard of the route and of the routes around it runs,
 * outermost first, and the handler runs only when all of them let the call through. The caller of a
 * call that goes on is read with [ZitadelKtor.principal] and [ZitadelKtor.session].
 *
 * A guard that reads the body, such as an HTTP signature, sees the body of a signed request, and
 * the handler still receives it.
 */
val ZitadelGuardPlugin =
    createRouteScopedPlugin(
        name = "ZitadelGuard",
        createConfiguration = ::ZitadelGuardPluginConfig,
    ) {
        if (pluginConfig.guard == null) {
            throw ZitadelAuthException.config("guard")
        }
        val node: RoutingNode = checkNotNull(route)
        val path = node.toString()
        val routes =
            application.attributes.computeIfAbsent(ROUTES) {
                Collections.synchronizedList(ArrayList<RegisteredGuard>())
            }
        routes.add(RegisteredGuard(path, pluginConfig))
        onCall { call -> guardCall(call, path) }
    }

/**
 * Runs the guards of the routes that the call passes, outermost first, and stops at the first
 * refusal or redirect. A guard that another install already ran for this call is skipped, so that
 * every guard runs once, whichever install reaches the call first.
 */
private suspend fun guardCall(call: PipelineCall, path: String) {
    val evaluated =
        call.attributes.computeIfAbsent(EVALUATED) {
            Collections.newSetFromMap(IdentityHashMap<ZitadelGuardPluginConfig, Boolean>())
        }
    val covering =
        call.application.attributes[ROUTES]
            .filter { covers(it.path, path) }
            .sortedBy { it.path.length }
    for (registered in covering) {
        val config = registered.config
        if (!evaluated.add(config)) {
            continue
        }
        val guard = config.guard ?: throw ZitadelAuthException.config("guard")
        val context = call.attributes.computeIfAbsent(ZitadelKtor.CONTEXT) { ZitadelGuardContext() }
        val request = ZitadelKtor.request(call, if (signed(call)) SIGNED_BODY else -1)
        val result =
            context.approve(guard, withContext(Dispatchers.IO) { guard.decide(request, context) })
        if (!settle(call, context, request, result)) {
            return
        }
    }
}

/** Whether a route at [prefix] covers the route at [path]: the same route, or a route below it. */
private fun covers(prefix: String, path: String): Boolean =
    path == prefix || path.startsWith(prefix.trimEnd('/') + "/")

/** Whether the call carries an HTTP signature, whose body is read for the guards. */
private fun signed(call: ApplicationCall): Boolean =
    call.request.headers.contains("signature-input")

/**
 * Applies the result of a guard to the call. A proceed keeps its headers, its cookies and its
 * caller on the call and returns true. A redirect or a refusal is answered, and returns false.
 */
private suspend fun settle(
    call: ApplicationCall,
    context: ZitadelGuardContext,
    request: ZitadelHttpRequest,
    result: ZitadelGuardResult,
): Boolean {
    val cookies = context.cookies(request)
    when (result) {
        is ZitadelProceed -> {
            result.headers.forEach { (name, value) ->
                if (!call.response.headers.contains(name)) {
                    call.response.headers.append(name, value)
                }
            }
            val sent = call.response.headers.values(HttpHeaders.SetCookie)
            cookies
                .filter { !sent.contains(it) }
                .forEach { call.response.headers.append(HttpHeaders.SetCookie, it) }
            result.principal?.let { call.attributes.put(ZitadelKtor.PRINCIPAL, it) }
            result.session?.let { call.attributes.put(ZitadelKtor.SESSION, it) }
            return true
        }
        is ZitadelRedirect -> {
            val secured = ZitadelGuardContext.secured(request, result.cookies)
            val response =
                ZitadelHttpResponse.redirect(result.location)
                    .withHeader(HttpHeaders.CacheControl, "no-store")
            ZitadelKtor.answer(call, withCookies(response, cookies + secured))
            return false
        }
        is ZitadelRefuse -> {
            ZitadelKtor.answer(call, withCookies(result.toResponse(), cookies))
            return false
        }
    }
}

/**
 * Adds the cookies to the response, and keeps the response out of shared caches when there are any.
 * A response without cookies is returned as it is.
 */
private fun withCookies(response: ZitadelHttpResponse, cookies: List<String>): ZitadelHttpResponse {
    if (cookies.isEmpty()) {
        return response
    }
    var out = response.withHeader(HttpHeaders.CacheControl, "private, no-store")
    for (cookie in cookies) {
        out = out.addHeader(HttpHeaders.SetCookie, cookie)
    }
    return out
}
