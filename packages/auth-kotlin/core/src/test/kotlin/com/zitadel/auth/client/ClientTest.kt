package com.zitadel.auth.client

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.auth.ZitadelAuthOptions
import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.testkit.ZitadelFakeIssuer
import com.zitadel.auth.testkit.ZitadelFakeUser
import com.zitadel.auth.testkit.ZitadelFixedClock
import java.io.ByteArrayInputStream
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.net.URI
import java.nio.charset.StandardCharsets
import java.time.Duration
import java.util.logging.Handler
import java.util.logging.LogRecord
import java.util.logging.Logger
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import org.junit.jupiter.api.Nested

private const val SERVER = "https://mcp.example.com/mcp"
private const val METADATA = "https://mcp.example.com/.well-known/oauth-protected-resource/mcp"
private const val SCOPE_REFUSAL = "Bearer error=\"insufficient_scope\", scope=\"a b\""

private val ADDRESSES_PRIVATE =
    listOf(
        "0.0.0.0",
        "0.1.2.3",
        "10.0.0.1",
        "100.64.0.1",
        "100.100.100.200",
        "127.0.0.1",
        "169.254.169.254",
        "172.16.0.1",
        "192.0.0.192",
        "192.0.2.1",
        "192.88.99.1",
        "192.168.1.1",
        "198.18.0.1",
        "198.19.255.1",
        "198.51.100.1",
        "203.0.113.1",
        "224.0.0.1",
        "240.0.0.1",
        "255.255.255.255",
        "::",
        "::1",
        "::127.0.0.1",
        "::ffff:127.0.0.1",
        "64:ff9b::a9fe:a9fe",
        "64:ff9b:1::a00:1",
        "100::1",
        "2001::1",
        "2001:db8::1",
        "2002:7f00:1::",
        "3fff::1",
        "fc00::1",
        "fd00::1",
        "fe80::1",
        "fec0::1",
        "ff02::1",
    )

private val ADDRESSES_PUBLIC =
    listOf(
        "1.1.1.1",
        "8.8.8.8",
        "100.128.0.1",
        "193.0.0.1",
        "2001:4860:4860::8888",
        "2606:4700:4700::1111",
    )

private data class AppClientCase(
    val name: String,
    val listed: List<String>,
    val server: String,
    val used: Boolean,
)

private val APP_CLIENT_CASES =
    listOf(
        AppClientCase(
            "the listed origin",
            listOf("https://mcp.example.com"),
            "https://mcp.example.com/mcp",
            true,
        ),
        AppClientCase(
            "a trailing slash",
            listOf("https://mcp.example.com/"),
            "https://mcp.example.com/mcp",
            true,
        ),
        AppClientCase(
            "the default port",
            listOf("https://mcp.example.com:443"),
            "https://mcp.example.com/mcp",
            true,
        ),
        AppClientCase(
            "another letter case",
            listOf("https://MCP.example.com"),
            "https://mcp.example.com/mcp",
            true,
        ),
        AppClientCase(
            "a local server",
            listOf("http://localhost:3000"),
            "http://localhost:3000/mcp",
            true,
        ),
        AppClientCase("an empty list", emptyList(), "https://mcp.example.com/mcp", false),
        AppClientCase(
            "another host",
            listOf("https://mcp.example.com"),
            "https://other.example.com/mcp",
            false,
        ),
        AppClientCase(
            "a subdomain",
            listOf("https://example.com"),
            "https://mcp.example.com/mcp",
            false,
        ),
        AppClientCase(
            "a longer host",
            listOf("https://mcp.example.com"),
            "https://mcp.example.com.other.test/mcp",
            false,
        ),
        AppClientCase(
            "another port",
            listOf("https://mcp.example.com"),
            "https://mcp.example.com:8443/mcp",
            false,
        ),
        AppClientCase(
            "another scheme",
            listOf("https://localhost:3000"),
            "http://localhost:3000/mcp",
            false,
        ),
    )

private val APP_CLIENT_REFUSED =
    listOf(
        "",
        "mcp.example.com",
        "http://mcp.example.com",
        "ftp://mcp.example.com",
        "https://mcp.example.com/mcp",
        "https://mcp.example.com?a=1",
        "https://mcp.example.com#a",
        "https://user@mcp.example.com",
        "https://*.example.com",
    )

private class World {
    val clock = ZitadelFixedClock(1_800_000_000L)
    val issuer = ZitadelFakeIssuer("https://issuer.example.com", clock)
    val answers = ArrayDeque<() -> ZitadelHttpResponse>()
    val sent = mutableListOf<ZitadelHttpRequest>()
    val tokens = mutableListOf<ZitadelHttpRequest>()
    val stored = LinkedHashMap<String, String>()
    val puts = mutableListOf<String>()
    val store = ZitadelMemoryTokenStore(clock)
    var published = SERVER
    var offered: List<Any> = listOf("a")
    var challengeMethods: List<String> = listOf("S256")
    var privateHosts: List<String> = listOf("mcp.example.com", "issuer.example.com")
    val options = ZitadelMcpClient.Options().appClientServers("https://mcp.example.com")
    lateinit var auth: ZitadelAuth

    fun client(): ZitadelMcpClient {
        auth =
            ZitadelAuth(
                ZitadelAuthConfig.builder()
                    .issuer(issuer.issuer())
                    .clientId("app")
                    .redirectUrl("https://app.example.com/auth/callback")
                    .secrets(ZitadelFakeUser.TEST_SECRET)
                    .lifetime(3600, 86_400)
                    .build(),
                ZitadelAuthOptions.builder()
                    .http(transport())
                    .clock(clock)
                    .allowedPrivateHosts(privateHosts)
                    .build(),
            )
        val recording =
            object : ZitadelTokenStore {
                override fun get(key: String): String? = store.get(key)

                override fun put(key: String, value: String, lifeSeconds: Long) {
                    stored[key] = value
                    puts.add(value)
                    store.put(key, value, lifeSeconds)
                }

                override fun take(key: String): String? = store.take(key)
            }
        return ZitadelMcpClient(auth, options.store(recording))
    }

    private fun transport(): ZitadelHttp =
        object : ZitadelHttp {
            override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse =
                answer(request, timeout)

            override fun stream(
                request: ZitadelHttpRequest,
                timeout: Duration,
                reader: (ZitadelHttpResponse, InputStream) -> Unit,
            ): ZitadelHttpResponse {
                val found = answer(request, timeout)
                if (found.status == 200) {
                    reader(found, ByteArrayInputStream(found.body))
                }
                return found
            }
        }

    private fun answer(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
        val url = request.url
        if (url.toString() == METADATA) {
            return ZitadelHttpResponse.json(
                200,
                Json.write(
                    mapOf(
                        "resource" to published,
                        "authorization_servers" to listOf(issuer.issuer()),
                        "scopes_supported" to offered,
                    ),
                ),
            )
        }
        if (url.host == "mcp.example.com") {
            sent.add(request)
            if (request.header("authorization") == null) {
                return ZitadelHttpResponse.of(401)
                    .withHeader("www-authenticate", "Bearer resource_metadata=\"$METADATA\"")
            }
            return if (answers.isEmpty()) ZitadelHttpResponse.of(200, "ok")
            else answers.removeFirst()()
        }
        if (url.path == "/.well-known/oauth-authorization-server") {
            return ZitadelHttpResponse.json(
                200,
                Json.write(
                    mapOf(
                        "issuer" to issuer.issuer(),
                        "authorization_endpoint" to issuer.issuer() + "/authorize",
                        "token_endpoint" to issuer.issuer() + "/token",
                        "code_challenge_methods_supported" to challengeMethods,
                        "scopes_supported" to listOf("offline_access"),
                    ),
                ),
            )
        }
        if (url.path == "/token") {
            tokens.add(request)
        }
        return issuer.send(request, timeout)
    }

    fun grants(): List<String?> = tokens.map { Params.parse(it.text()).get("grant_type") }

    fun open(sealed: String?): Map<String, Any?> {
        val sealer = ZitadelSealer(listOf(ZitadelSecret.of(ZitadelFakeUser.TEST_SECRET)))
        return Json.`object`(requireNotNull(sealer.open("mcp-client", sealed)))
    }

    fun login(client: ZitadelMcpClient): ZitadelHttp {
        val url = loginUrl { client.connect(ZitadelResourceUrl.of(SERVER), "ada") }
        client.finish(callback(url, "code=c"), "ada")
        return client.connect(ZitadelResourceUrl.of(SERVER), "ada")
    }
}

private fun refused(work: () -> Unit): ZitadelErrorCode =
    assertFailsWith<ZitadelAuthException>(block = work).code()

private fun loginUrl(work: () -> Unit): URI {
    val error = assertFailsWith<ZitadelAuthException>(block = work)
    assertEquals(ZitadelErrorCode.LOGIN_REQUIRED, error.code())
    return requireNotNull(error.loginUrl())
}

private fun query(url: URI, name: String): String? = Params.parse(url.rawQuery).get(name)

private fun callback(loginUrl: URI, params: String): ZitadelHttpRequest =
    ZitadelHttpRequest.get(
        "https://app.example.com/auth/callback?" + params + "&state=" + query(loginUrl, "state"),
    )

private fun get(fetch: ZitadelHttp, url: String): ZitadelHttpResponse =
    fetch.send(ZitadelHttpRequest.get(url), Duration.ofSeconds(5))

private fun refusal(status: Int, challenge: String): () -> ZitadelHttpResponse = {
    ZitadelHttpResponse.of(status).withHeader("www-authenticate", challenge)
}

private fun appClient(
    privateHosts: List<String>,
    server: String,
    vararg listed: String,
): ZitadelMcpClient {
    val issuer = "https://zitadel.example.com"
    val http = ZitadelHttp { request, _ ->
        val url = request.url.toString()
        when {
            url.startsWith("$issuer/") ->
                ZitadelHttpResponse.json(
                    200,
                    Json.write(
                        mapOf(
                            "issuer" to issuer,
                            "authorization_endpoint" to "$issuer/authorize",
                            "token_endpoint" to "$issuer/token",
                            "jwks_uri" to "$issuer/keys",
                            "code_challenge_methods_supported" to listOf("S256"),
                        ),
                    ),
                )
            url.contains("/.well-known/oauth-protected-resource") ->
                ZitadelHttpResponse.json(
                    200,
                    Json.write(
                        mapOf("resource" to server, "authorization_servers" to listOf(issuer)),
                    ),
                )
            else -> ZitadelHttpResponse.of(401)
        }
    }
    val auth =
        ZitadelAuth(
            ZitadelAuthConfig.builder()
                .issuer(issuer)
                .clientId("app")
                .clientSecret("test-only")
                .redirectUrl("https://app.example.com/auth/callback")
                .secrets("0123456789abcdef0123456789abcdef")
                .lifetime(3600, 86_400)
                .build(),
            ZitadelAuthOptions.builder().http(http).allowedPrivateHosts(privateHosts).build(),
        )
    return ZitadelMcpClient(auth, ZitadelMcpClient.Options().appClientServers(*listed))
}

class ClientTest {
    @Test
    fun theTransportOfTheApplicationGetsTheCheckedAddress() {
        val seen = mutableListOf<String?>()
        val http = ZitadelHttp { request, _ ->
            seen.add(request.pinnedAddress)
            ZitadelHttpResponse.of(404)
        }
        val clock = ZitadelFixedClock(1_800_000_000L)
        val auth =
            ZitadelAuth(
                ZitadelAuthConfig.builder()
                    .issuer("https://issuer.example.com")
                    .clientId("app")
                    .redirectUrl("https://app.example.com/auth/callback")
                    .secrets(ZitadelFakeUser.TEST_SECRET)
                    .lifetime(3600, 86_400)
                    .build(),
                ZitadelAuthOptions.builder().http(http).clock(clock).build(),
            )
        val client = ZitadelMcpClient(auth, ZitadelMcpClient.Options())
        assertFailsWith<ZitadelAuthException> {
            client.connect(ZitadelResourceUrl.of("https://93.184.216.34/mcp"), "ada")
        }
        assertEquals("93.184.216.34", seen[0])
    }

    @Nested
    inner class ConnectLogsInAndCallsTheServer {
        private val world = World()
        private val server = ZitadelResourceUrl.of(SERVER)

        @Test
        fun asksForALoginWithPKCEResourceAndTheScopesOfTheServer() {
            val client = world.client()
            val url = loginUrl { client.connect(server, "ada") }
            assertEquals(SERVER, query(url, "resource"))
            assertEquals("S256", query(url, "code_challenge_method"))
            assertEquals("a offline_access", query(url, "scope"))
            assertEquals("app", query(url, "client_id"))
        }

        @Test
        fun sendsTheTokenOfTheOwnerAfterTheLogin() {
            val fetch = world.login(world.client())
            assertEquals("ok", get(fetch, SERVER).text())
            assertTrue(world.sent.last().header("authorization")?.startsWith("Bearer ") == true)
            assertEquals(SERVER, Params.parse(world.tokens[0].text()).get("resource"))
        }

        @Test
        fun completesALoginOnceAndOnlyForItsOwner() {
            val client = world.client()
            val url = loginUrl { client.connect(server, "ada") }
            assertEquals(
                ZitadelErrorCode.CALLBACK_INVALID,
                refused { client.finish(callback(url, "code=c"), "eve") },
            )
            assertEquals(
                ZitadelErrorCode.CALLBACK_INVALID,
                refused { client.finish(callback(url, "code=c"), "ada") },
            )
        }

        @Test
        fun refusesAnAnswerOfAnotherIssuer() {
            val client = world.client()
            val url = loginUrl { client.connect(server, "ada") }
            assertEquals(
                ZitadelErrorCode.ISSUER_MISMATCH,
                refused { client.finish(callback(url, "code=c&iss=https://evil.example"), "ada") },
            )
        }

        @Test
        fun haveTheFormAndTheKeysThatAllLibrariesShare() {
            world.login(world.client())
            for (key in world.stored.keys) {
                assertTrue(Regex("zitadel:mcp:[0-9a-f]{64}").matches(key), key)
            }
            val attempt = world.open(world.puts[0])
            val grant = world.open(world.puts[1])
            for (record in listOf(attempt, grant)) {
                assertEquals("ada", record["owner"])
                assertEquals(SERVER, record["server"])
                assertEquals(world.issuer.issuer(), record["issuer"])
            }
            assertNotNull(attempt["verifier"])
            assertEquals("app", grant["clientId"])
            assertNotNull(grant["access"])
            assertNotNull(grant["expires"])
            assertFalse(grant.containsKey("verifier"))
        }

        @Test
        fun sendsATokenOfTheClientCredentialsGrant() {
            val call = world.client().connectService(server)
            assertEquals(200, get(call, SERVER).status)
            assertEquals(listOf("client_credentials"), world.grants())
            assertTrue(world.sent.last().header("authorization")?.startsWith("Bearer ") == true)
        }

        @Test
        fun takesTheScopesOfTheServer() {
            val rows =
                listOf(
                    Pair("default", "a b c"),
                    Pair("listed", "b team:t"),
                    Pair("empty", ""),
                )
            for ((accepted, expected) in rows) {
                val row = World()
                row.offered =
                    listOf(
                        "a b",
                        "urn:zitadel:iam:org:project:id:x:aud",
                        "URN:Zitadel:x",
                        "team:t",
                        "c IdP:g",
                        7,
                    )
                if (accepted != "default") {
                    row.options.serverScopes(
                        if (accepted == "empty") {
                            emptyList()
                        } else {
                            listOf(ZitadelScope.of("b"), ZitadelScope.of("team:t"))
                        },
                    )
                }
                val client = row.client()
                val url = loginUrl { client.connect(server, "ada") }
                assertEquals((expected + " offline_access").trim(), query(url, "scope"), accepted)
                get(client.connectService(server), SERVER)
                val granted = Params.parse(row.tokens[0].text()).get("scope")
                assertEquals(expected, granted ?: "", accepted)
            }
        }
    }

    @Nested
    inner class TheTokenStaysBelowTheServerAddress {
        @Test
        fun neverSendsTheTokenTo() {
            val addresses =
                listOf(
                    "https://evil.example/mcp",
                    "https://mcp.example.com/mcpx",
                    "$SERVER/..%2fadmin",
                    "$SERVER/%2e%2e%2fadmin",
                    "$SERVER/..%5Cadmin",
                    "$SERVER/a%2Fb",
                )
            for (address in addresses) {
                val world = World()
                val fetch = world.login(world.client())
                assertEquals(
                    ZitadelErrorCode.CONFIG_INVALID,
                    refused { get(fetch, address) },
                    address,
                )
            }
        }

        @Test
        fun takesAServerThatPublishesItsAddressWithTheDefaultPort() {
            val world = World()
            world.published = "https://mcp.example.com:443/mcp"
            val client = world.client()
            loginUrl { client.connect(ZitadelResourceUrl.of(SERVER), "ada") }
        }

        @Test
        fun refusesAServerThatPublishesAnotherAddress() {
            for (published in listOf("https://mcp.example.com:8443/mcp", "not an address")) {
                val world = World()
                world.published = published
                val client = world.client()
                assertEquals(
                    ZitadelErrorCode.SERVER_REFUSED,
                    refused { client.connect(ZitadelResourceUrl.of(SERVER), "ada") },
                    published,
                )
            }
        }

        @Test
        fun sendsTheTokenOfAServiceToNoOtherAddress() {
            val call = World().client().connectService(ZitadelResourceUrl.of(SERVER))
            assertEquals(
                ZitadelErrorCode.CONFIG_INVALID,
                refused { get(call, "https://other.example.com/") },
            )
        }
    }

    @Nested
    inner class RenewalAndStepUps {
        @Test
        fun renewsBeforeExpiryAndAfterInvalidToken() {
            val world = World()
            val fetch = world.login(world.client())
            world.clock.advance(Duration.ofSeconds(280))
            get(fetch, SERVER)
            world.answers.add(refusal(401, "Bearer error=\"invalid_token\""))
            assertEquals("ok", get(fetch, SERVER).text())
            assertEquals(2, world.grants().count { it == "refresh_token" })
        }

        @Test
        fun startsANewLoginWithTheLargerScopeAtMostTwice() {
            val world = World()
            val fetch = world.login(world.client())
            repeat(3) { world.answers.add(refusal(403, SCOPE_REFUSAL)) }
            assertEquals("a offline_access b", query(loginUrl { get(fetch, SERVER) }, "scope"))
            loginUrl { get(fetch, SERVER) }
            assertEquals(ZitadelErrorCode.PERMISSION_MISSING, refused { get(fetch, SERVER) })
        }

        @Test
        fun keepsATokenThatWasRenewedWhileACallWasRunning() {
            val world = World()
            val fetch = world.login(world.client())
            world.answers.add(refusal(403, SCOPE_REFUSAL))
            loginUrl { get(fetch, SERVER) }
            world.answers.add {
                world.clock.advance(Duration.ofSeconds(3600))
                get(fetch, SERVER)
                ZitadelHttpResponse.of(200, "ok")
            }
            get(fetch, SERVER)
            val saved = world.open(world.puts.last())
            val renewals =
                world.tokens
                    .map { Params.parse(it.text()) }
                    .filter { it.get("grant_type") == "refresh_token" }
            assertEquals(1, renewals.size)
            assertNull(saved["stepUps"])
            assertNotEquals(renewals[0].get("refresh_token"), saved["refresh"])
        }

        @Test
        fun carriesTheTokenOnAStreamAndRenewsItAfterInvalidToken() {
            val world = World()
            val fetch = world.login(world.client())
            world.answers.add(refusal(401, "Bearer error=\"invalid_token\""))
            val read = ByteArrayOutputStream()
            fetch.stream(ZitadelHttpRequest.get(SERVER), Duration.ofSeconds(5)) { _, body ->
                body.transferTo(read)
            }
            assertEquals("ok", read.toString(StandardCharsets.UTF_8))
            assertNotNull(world.sent.last().header("authorization"))
            assertEquals(1, world.grants().count { it == "refresh_token" })
        }

        @Test
        fun getsANewTokenOnceForInvalidToken() {
            val world = World()
            val call = world.client().connectService(ZitadelResourceUrl.of(SERVER))
            world.answers.add(refusal(401, "Bearer error=\"invalid_token\""))
            assertEquals(200, get(call, SERVER).status)
            assertEquals(2, world.tokens.size)
        }

        @Test
        fun givesPermissionMissingBecauseAJobCannotLogInAgain() {
            val world = World()
            val call = world.client().connectService(ZitadelResourceUrl.of(SERVER))
            world.answers.add(refusal(403, "Bearer error=\"insufficient_scope\""))
            assertEquals(ZitadelErrorCode.PERMISSION_MISSING, refused { get(call, SERVER) })
        }

        @Test
        fun dropsAReservedScopeOfAChallenge() {
            val world = World()
            val fetch = world.login(world.client())
            world.answers.add(
                refusal(403, "Bearer error=\"insufficient_scope\", scope=\"a urn:zitadel:x b\""),
            )
            assertEquals("a offline_access b", query(loginUrl { get(fetch, SERVER) }, "scope"))
        }
    }

    @Nested
    inner class ConnectRefusesPrivateAndPlainAddresses {
        @Test
        fun fails() {
            val rows =
                listOf(
                    Pair("no allowed issuer", "issuer_not_allowed"),
                    Pair("no PKCE", "server_refused"),
                    Pair("a loopback address", "server_refused"),
                    Pair("a name that does not resolve", "server_refused"),
                )
            for ((flaw, code) in rows) {
                val world = World()
                var target = SERVER
                when (flaw) {
                    "no allowed issuer" -> world.options.allowedIssuers(emptyList())
                    "no PKCE" -> world.challengeMethods = emptyList()
                    else -> {
                        world.privateHosts = emptyList()
                        target =
                            if (flaw.startsWith("a loopback")) "https://127.0.0.1/mcp"
                            else "https://nowhere.invalid/mcp"
                    }
                }
                val client = world.client()
                val address = ZitadelResourceUrl.of(target)
                assertEquals(code, refused { client.connect(address, "ada") }.wire(), flaw)
            }
        }

        @Test
        fun refusesToStart() {
            val registrations = World()
            registrations.options.registrations()
            val registrationsError =
                assertFailsWith<ZitadelAuthException> { registrations.client() }
            assertEquals("registrations", registrationsError.field())

            val redirect = World()
            redirect.options.redirectUrl("http://app.example.com/cb")
            val redirectError = assertFailsWith<ZitadelAuthException> { redirect.client() }
            assertEquals("redirectUrl", redirectError.field())
        }

        @Test
        fun refusesTheSharedPrivateAddresses() {
            for (address in ADDRESSES_PRIVATE) {
                assertTrue(PrivateAddresses.isPrivate(address), address)
            }
            for (address in ADDRESSES_PUBLIC) {
                assertFalse(PrivateAddresses.isPrivate(address), address)
            }
        }

        @Test
        fun aStoreOfTheCallerNeedsSecrets() {
            val auth =
                ZitadelAuth(
                    ZitadelAuthConfig.builder()
                        .issuer("https://zitadel.example.com")
                        .clientId("app")
                        .build(),
                    ZitadelAuthOptions.builder().build(),
                )
            val shared =
                object : ZitadelTokenStore {
                    override fun get(key: String): String? = null

                    override fun put(key: String, value: String, lifeSeconds: Long) {}

                    override fun take(key: String): String? = null
                }
            val error =
                assertFailsWith<ZitadelAuthException> {
                    ZitadelMcpClient(
                        auth,
                        ZitadelMcpClient.Options()
                            .redirectUrl("https://app.example.com/callback")
                            .store(shared),
                    )
                }
            assertEquals("secrets", error.field())
            ZitadelMcpClient(
                auth,
                ZitadelMcpClient.Options()
                    .redirectUrl("https://app.example.com/callback")
                    .store(ZitadelMemoryTokenStore(auth.services().clock)),
            )
        }

        @Test
        fun refusesARedirectAddressWithAFragment() {
            val world = World()
            world.options.redirectUrl("https://app.example.com/auth/callback#part")
            val error = assertFailsWith<ZitadelAuthException> { world.client() }
            assertEquals("redirectUrl", error.field())
        }

        @Test
        fun warnsAboutAStoreThatOnlyThisProcessHas() {
            val seen = mutableListOf<String?>()
            val logger = Logger.getLogger("zitadel.auth")
            val handler =
                object : Handler() {
                    override fun publish(record: LogRecord) {
                        seen.add(record.message)
                    }

                    override fun flush() {}

                    override fun close() {}
                }
            logger.addHandler(handler)
            try {
                appClient(emptyList(), "https://mcp.example.com")
            } finally {
                logger.removeHandler(handler)
            }
            assertEquals<List<String?>>(listOf("config_invalid (store)"), seen)
        }
    }

    @Nested
    inner class OnlyPublicAddressesAreDialed {
        @Test
        fun refusesAPrivateAddress() {
            val addresses =
                listOf(
                    "127.0.0.1",
                    "[::1]",
                    "169.254.169.254",
                    "10.0.0.1",
                    "100.100.100.200",
                    "0.0.0.0",
                    "[::ffff:127.0.0.1]",
                    "[64:ff9b::a9fe:a9fe]",
                    "[64:ff9b:1::a00:1]",
                    "[2002:7f00:1::]",
                    "[::127.0.0.1]",
                    "198.18.0.1",
                    "198.19.255.1",
                    "192.0.0.192",
                    "240.0.0.1",
                    "[2001::1]",
                )
            for (address in addresses) {
                val world = World()
                world.privateHosts = emptyList()
                val client = world.client()
                val server = ZitadelResourceUrl.of("https://$address/mcp")
                assertEquals(
                    ZitadelErrorCode.SERVER_REFUSED,
                    refused { client.connect(server, "ada") },
                    address,
                )
                assertEquals(0, world.sent.size, address)
            }
        }
    }

    @Nested
    inner class AppClientServerVectors {
        @Test
        fun usesTheApplicationClientOnlyForListedServers() {
            for (case in APP_CLIENT_CASES) {
                val found =
                    appClient(
                        listOf(
                            "zitadel.example.com",
                            "localhost",
                            "mcp.example.com",
                            "other.example.com",
                            "mcp.example.com.other.test",
                        ),
                        case.server,
                        *case.listed.toTypedArray(),
                    )
                val thrown =
                    assertFailsWith<ZitadelAuthException>(case.name) {
                        found.connect(ZitadelResourceUrl.of(case.server), "ada")
                    }
                val expected = if (case.used) "login_required" else "server_refused"
                assertEquals(expected, thrown.code().wire(), case.name)
            }
            for (value in APP_CLIENT_REFUSED) {
                val options = ZitadelMcpClient.Options()
                val thrown =
                    assertFailsWith<ZitadelAuthException>(value) { options.appClientServers(value) }
                assertEquals("config_invalid", thrown.code().wire(), value)
            }
        }
    }
}
