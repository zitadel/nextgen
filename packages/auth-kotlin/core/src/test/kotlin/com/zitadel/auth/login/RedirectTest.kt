package com.zitadel.auth.login

import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import java.time.Duration
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

private const val CALLBACK = "https://app.example.com/auth/callback"

private const val COOKIE_SECRET = "\"0123456789abcdef0123456789abcdef\""

private const val COOKIE_PAYLOADS =
    "[{\"name\":\"session\",\"purpose\":\"session\",\"now\":1700000000,\"sealed\":\"AYnhwmiAynDDpC3TNcsLV" +
        "pq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi" +
        "2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94B" +
        "RBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu" +
        "5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r" +
        "0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1" +
        "LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV" +
        "\",\"json\":{\"id\":\"s1\",\"user_id\":\"ada\",\"server_session_id\":\"z1\",\"team\":\"acme\",\"auth" +
        "_time\":1700000000,\"acr\":\"mfa\",\"amr\":[\"pwd\",\"mfa\"],\"claims\":{\"sub\":\"ada\"},\"tokens\"" +
        ":{\"access_token\":\"access-1\",\"expires_at\":1700003600,\"refresh_token\":\"refresh-1\",\"id_token" +
        "\":\"id-1\"},\"resources\":{\"https://api.example.com\":{\"access_token\":\"access-1\",\"expires_at" +
        "\":1700003600,\"refresh_token\":\"refresh-1\",\"id_token\":\"id-1\"}},\"created_at\":1700000000,\"la" +
        "st_used\":1700000000}},{\"name\":\"login attempts\",\"purpose\":\"attempt\",\"now\":1700000000,\"sea" +
        "led\":\"ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4Ea" +
        "iDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XG" +
        "Mwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGW" +
        "P1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX\",\"json\":[{\"state\":\"state-1\",\"nonce\":\"nonce-1" +
        "\",\"verifier\":\"verifier-1\",\"return_to\":\"/home\",\"scopes\":[\"openid\",\"offline_access\"],\"" +
        "created_at\":1700000000,\"team\":\"acme\",\"assurance\":{\"mfa\":true,\"maxAgeSeconds\":300,\"acrVal" +
        "ues\":[\"mfa\"]}}]}]"

private const val RESOURCES_SECRET = "\"0123456789abcdef0123456789abcdef\""

private const val RESOURCES_PAYLOADS =
    "[{\"json\":{\"id\":\"s1\",\"user_id\":\"ada\",\"tokens\":{\"access_token\":\"access-1\",\"expires_at" +
        "\":1700003600,\"refresh_token\":\"refresh-1\"},\"resources\":{\"https://api.example.com\":{\"access_" +
        "token\":\"access-2\",\"expires_at\":1700003600},\"https://calendar.example.com\":{},\"https://payrol" +
        "l.example.com\":{\"project\":\"287456\"}},\"created_at\":1700000000,\"last_used\":1700000000},\"name" +
        "\":\"session\",\"now\":1700000000,\"purpose\":\"session\",\"sealed\":\"AYdqNb0uu-dJ2dZBHCujumz9OpuAE" +
        "Z_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-" +
        "JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xq" +
        "lhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVG" +
        "aKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Z" +
        "d7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ\"},{\"json\":[{\"state\":\"state-1\"" +
        ",\"nonce\":\"nonce-1\",\"verifier\":\"verifier-1\",\"return_to\":\"/home\",\"created_at\":1700000000" +
        ",\"resources\":[\"https://calendar.example.com\",\"https://payroll.example.com\"],\"projects\":{\"ht" +
        "tps://payroll.example.com\":\"287456\"}}],\"name\":\"login attempts\",\"now\":1700000000,\"purpose\"" +
        ":\"attempt\",\"sealed\":\"AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48l" +
        "ebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7h" +
        "bt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0" +
        "_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o\"}]"

private const val RETURN_TO_ORIGIN = "\"https://app.example.com/auth/callback\""

private const val RETURN_TO_SAFE =
    "[{\"value\":\"/\",\"path\":\"/\"},{\"value\":\"/orders\",\"path\":\"/orders\"},{\"value\":\"/orders?" +
        "page=2#top\",\"path\":\"/orders\"},{\"value\":\"https://app.example.com/orders\",\"path\":\"/orders" +
        "\"}]"

private const val RETURN_TO_REFUSED =
    "[\"\",\"orders\",\"https://evil.example.com/\",\"//evil.com\",\"/\\\\evil.com\",\"\\\\\\\\evil.com\"" +
        ",\"/%5Cevil.com\",\"/\\tevil.com\",\"/\\n/evil.com\",\" /orders\",\"https://user@app.example.com/\"," +
        "\"javascript:alert(1)\",\"http://app.example.com/orders\",\"/%2F%2Fevil.com\"]"

private class FixedClock(epochSecond: Long) : ZitadelClock {
    private var current: Instant = Instant.ofEpochSecond(epochSecond)

    override fun now(): Instant = current

    fun advance(by: Duration) {
        current = current.plus(by)
    }
}

private fun attempt(state: String, assurance: ZitadelAssurance?): ZitadelLoginAttempt =
    ZitadelLoginAttempt(state, "n", "v", "/", 10_000L, null, assurance, null, null, null)

private fun holding(cookie: String): ZitadelHttpRequest =
    ZitadelHttpRequest.get(CALLBACK).withHeader("cookie", cookie.split(";")[0])

private fun resolve(value: String?): String = ZitadelReturnTo.resolve(value, CALLBACK, "/d")

private fun read(secret: String, payload: Map<String, Any?>): List<ZitadelLoginAttempt> {
    val sealer = ZitadelSealer(listOf(ZitadelSecret.of(secret)))
    val clock = FixedClock((payload["now"] as Number).toLong())
    return ZitadelAttemptCookie(sealer, clock, false)
        .read(
            ZitadelHttpRequest.get("http://localhost/")
                .withHeader("cookie", "zitadel-attempt=" + payload["sealed"]),
        )
}

class RedirectTest {
    private val sealer = ZitadelSealer(listOf(ZitadelSecret.of("a".repeat(32))))
    private val clock = FixedClock(10_000L)
    private val attempts = ZitadelAttemptCookie(sealer, clock, true)

    @Test
    fun parseReturnTo() {
        assertEquals("/orders?a=1#b", resolve("/orders?a=1#b"))
        assertEquals("/", resolve("/"))
        val refused: List<String?> =
            listOf(
                null,
                "https://evil.example",
                "//evil.example",
                "/\\evil.com",
                "\\\\evil.com",
                "/%5Cevil.com",
                "/a\tb",
                "/a\nb",
                "orders",
                "http://app.example.com/a",
                "/%2F%2Fevil",
                "javascript:alert(1)",
                "/a\n",
                " /a",
                "",
                "https://u@app.example.com/a",
                "https://app.example.com//evil",
            )
        for (value in refused) {
            assertEquals("/d", resolve(value), value.toString())
        }
        assertEquals("/a", resolve("https://app.example.com/a"))
    }

    @Test
    fun attemptCookie() {
        val header = attempts.write(listOf(attempt("s", ZitadelAssurance(true, 2L, listOf("x")))))
        assertTrue(
            header.startsWith("__Host-zitadel-attempt=") &&
                header.contains("Secure") &&
                header.contains("HttpOnly"),
            header,
        )
        val value = header.substring(header.indexOf('=') + 1, header.indexOf(';'))
        val wire = Json.map(Json.list(opened(value)).first())
        assertEquals(
            Json.parse("{\"mfa\":true,\"maxAgeSeconds\":2,\"acrValues\":[\"x\"]}"),
            wire["assurance"],
        )
        val many = "abcdefg".map { attempt(it.toString(), null) }
        assertEquals(
            listOf("c", "d", "e", "f", "g"),
            attempts.read(holding(attempts.write(many))).map { it.state },
        )
        val old = holding(attempts.write(listOf(attempt("s", null))))
        clock.advance(Duration.ofMinutes(11))
        assertTrue(attempts.read(old).isEmpty())
        assertTrue(attempts.write(emptyList()).contains("Max-Age=0"))
    }

    private fun opened(value: String): Any? = sealer.open("attempt", value)?.let { Json.parse(it) }

    @Test
    fun attemptPayloads() {
        val payload =
            Json.list(Json.parse(COOKIE_PAYLOADS))
                .map { Json.map(it) }
                .first { it["name"] == "login attempts" }
        val list = read(requireNotNull(Json.text(Json.parse(COOKIE_SECRET))), payload)
        assertEquals(1, list.size)
        assertEquals("state-1", list[0].state)
        assertEquals("verifier-1", list[0].verifier)
        assertEquals(true, list[0].assurance?.mfa)
        assertEquals(300L, list[0].assurance?.maxAgeSeconds)
        assertEquals(listOf("mfa"), list[0].assurance?.acr)
    }

    @Test
    fun resourceAttempt() {
        val list =
            read(
                requireNotNull(Json.text(Json.parse(RESOURCES_SECRET))),
                Json.map(Json.list(Json.parse(RESOURCES_PAYLOADS))[1]),
            )
        assertEquals(1, list.size)
        assertEquals(2, list[0].resources?.size)
        assertEquals("287456", list[0].projects?.get("https://payroll.example.com"))
    }

    @Test
    fun returnToCases() {
        val origin = requireNotNull(Json.text(Json.parse(RETURN_TO_ORIGIN)))
        for (one in Json.list(Json.parse(RETURN_TO_SAFE))) {
            val case = Json.map(one)
            val value = requireNotNull(Json.text(case["value"]))
            val got = ZitadelReturnTo.resolve(value, origin, "/fallback")
            assertEquals(case["path"], got.substringBefore('?').substringBefore('#'), value)
        }
        for (one in Json.list(Json.parse(RETURN_TO_REFUSED))) {
            val value = requireNotNull(one as? String)
            assertEquals("/fallback", ZitadelReturnTo.resolve(value, origin, "/fallback"), value)
        }
    }
}
