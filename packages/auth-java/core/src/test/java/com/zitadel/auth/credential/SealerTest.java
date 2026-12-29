package com.zitadel.auth.credential;

import com.zitadel.auth.failure.ZitadelAuthException;
import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.internal.Json;
import java.util.List;

class SealerTest {
    private static final String COOKIE =
            "{\"cases\":[{\"plaintext\":\"{\\\"sub\\\":\\\"ada\\\"}\",\"purpose\":\"session\",\"sealed\":\"AUxfJC" +
            "7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66\"},{\"plaintext\":\"\",\"purpose\":\"attempt\",\"" +
            "sealed\":\"AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo\"}],\"secret\":\"0123456789abcdef0123456789abcdef" +
            "\",\"names\":{\"session\":\"__Host-zitadel-session\",\"chunk\":\"__Host-zitadel-session.{1..9}\",\"a" +
            "ttempt\":\"__Host-zitadel-attempt\",\"logout\":\"__Host-zitadel-logout\"},\"chunkSize\":4000,\"maxCh" +
            "unks\":9,\"loopbackDropsPrefix\":true,\"purposes\":[\"session\",\"session-id\",\"attempt\",\"logout" +
            "\",\"renewal\",\"service-token\",\"mcp-question\",\"mcp-client\",\"dpop-nonce\"],\"payloads\":[{\"na" +
            "me\":\"session\",\"purpose\":\"session\",\"now\":1700000000,\"sealed\":\"AYnhwmiAynDDpC3TNcsLVpq0Rgt" +
            "qWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdiz" +
            "XScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5" +
            "D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWX" +
            "tDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1" +
            "e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3u" +
            "NloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV\",\"js" +
            "on\":{\"id\":\"s1\",\"user_id\":\"ada\",\"server_session_id\":\"z1\",\"team\":\"acme\",\"auth_time\"" +
            ":1700000000,\"acr\":\"mfa\",\"amr\":[\"pwd\",\"mfa\"],\"claims\":{\"sub\":\"ada\"},\"tokens\":{\"acc" +
            "ess_token\":\"access-1\",\"expires_at\":1700003600,\"refresh_token\":\"refresh-1\",\"id_token\":\"id" +
            "-1\"},\"resources\":{\"https://api.example.com\":{\"access_token\":\"access-1\",\"expires_at\":17000" +
            "03600,\"refresh_token\":\"refresh-1\",\"id_token\":\"id-1\"}},\"created_at\":1700000000,\"last_used" +
            "\":1700000000}},{\"name\":\"login attempts\",\"purpose\":\"attempt\",\"now\":1700000000,\"sealed\":" +
            "\"ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xl" +
            "u6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sx" +
            "DUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrF" +
            "r1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX\",\"json\":[{\"state\":\"state-1\",\"nonce\":\"nonce-1\",\"ve" +
            "rifier\":\"verifier-1\",\"return_to\":\"/home\",\"scopes\":[\"openid\",\"offline_access\"],\"created" +
            "_at\":1700000000,\"team\":\"acme\",\"assurance\":{\"mfa\":true,\"maxAgeSeconds\":300,\"acrValues\":[" +
            "\"mfa\"]}}]}]}";

    private static final String RESOURCES =
            "{\"audience\":[{\"accepted\":true,\"aud\":[\"287456\"],\"dialect\":\"v4\",\"name\":\"v4 with a proje" +
            "ct\",\"project\":\"287456\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":false,\"aud" +
            "\":[\"https://payroll.example.com\"],\"dialect\":\"v4\",\"name\":\"v4 with a project, only the resou" +
            "rce\",\"project\":\"287456\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":true,\"aud" +
            "\":[\"https://payroll.example.com\"],\"dialect\":\"v4\",\"name\":\"v4 without a project\",\"resource" +
            "\":\"https://payroll.example.com\"},{\"accepted\":false,\"aud\":[\"287456\"],\"dialect\":\"v4\",\"na" +
            "me\":\"v4 without a project, another audience\",\"resource\":\"https://payroll.example.com\"},{\"acc" +
            "epted\":false,\"aud\":[\"287456\"],\"dialect\":\"v5\",\"name\":\"v5 ignores the project\",\"project" +
            "\":\"287456\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":false,\"aud\":[\"https://p" +
            "ayroll.example.com/\"],\"dialect\":\"v5\",\"name\":\"a slash is another address\",\"resource\":\"htt" +
            "ps://payroll.example.com\"}],\"payloads\":[{\"json\":{\"id\":\"s1\",\"user_id\":\"ada\",\"tokens\":{" +
            "\"access_token\":\"access-1\",\"expires_at\":1700003600,\"refresh_token\":\"refresh-1\"},\"resources" +
            "\":{\"https://api.example.com\":{\"access_token\":\"access-2\",\"expires_at\":1700003600},\"https://" +
            "calendar.example.com\":{},\"https://payroll.example.com\":{\"project\":\"287456\"}},\"created_at\":1" +
            "700000000,\"last_used\":1700000000},\"name\":\"session\",\"now\":1700000000,\"purpose\":\"session\"," +
            "\"sealed\":\"AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMy" +
            "kfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9" +
            "svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900" +
            "L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNF" +
            "qs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIj" +
            "DcwOZ\"},{\"json\":[{\"state\":\"state-1\",\"nonce\":\"nonce-1\",\"verifier\":\"verifier-1\",\"retur" +
            "n_to\":\"/home\",\"created_at\":1700000000,\"resources\":[\"https://calendar.example.com\",\"https:/" +
            "/payroll.example.com\"],\"projects\":{\"https://payroll.example.com\":\"287456\"}}],\"name\":\"login" +
            " attempts\",\"now\":1700000000,\"purpose\":\"attempt\",\"sealed\":\"AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg" +
            "0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDG" +
            "DHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf" +
            "4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokg" +
            "qnsIRYfrhs2nkAqK39o\"}],\"secret\":\"0123456789abcdef0123456789abcdef\"}";

    private static ZitadelSealer sealer(Object secret) {
        return new ZitadelSealer(List.of(ZitadelSecret.of(Json.text(secret))));
    }

    @Test
    void opensTheValueSealedForPurpose() {
        var file = Json.object(COOKIE);
        ZitadelSealer sealer = sealer(file.get("secret"));
        for (var one : Json.list(file.get("cases"))) {
            Map<String, Object> c = Json.map(one);
            assertEquals(c.get("plaintext"), sealer.open(Json.text(c.get("purpose")), Json.text(c.get("sealed"))));
        }
    }

    @Test
    void opensTheSharedPayloads() {
        Map<String, String> files = Map.of("cookie", COOKIE, "resources", RESOURCES);
        for (var name : List.of("cookie", "resources")) {
            var payloads = Json.object(files.get(name));
            for (var one : Json.list(payloads.get("payloads"))) {
                var c = Json.map(one);
                String plain = sealer(payloads.get("secret")).open(Json.text(c.get("purpose")),
                        Json.text(c.get("sealed")));
                assertEquals(Json.parse(Json.write(c.get("json"))), Json.parse(plain), Json.text(c.get("name")));
            }
        }
    }

    @Test
    void refusesTheSecrets() {
        var field = (java.util.function.Function<org.junit.jupiter.api.function.Executable, String>) run ->
                assertThrows(ZitadelAuthException.class, run).field();
        assertEquals("secrets", field.apply(() -> new ZitadelSealer(List.of())));
        assertEquals("secrets", field.apply(() -> new ZitadelSealer(List.of(ZitadelSecret.of("short")))));
        assertEquals("secrets", field.apply(() -> new ZitadelSealer(null)));
    }

    @Test
    void opensWhatItSealedAlsoAfterANewFirstSecret() {
        var value = sealer("a".repeat(32)).seal("session", "text");
        var rotated = new ZitadelSealer(List.of(ZitadelSecret.of("b".repeat(32)), ZitadelSecret.of("a".repeat(32))));
        assertEquals("text", rotated.open("session", value));
    }

    @Test
    void refusesAChangeAnotherPurposeAnotherSecretAndJunk() {
        var sealer = sealer("a".repeat(32));
        var value = sealer.seal("session", "text");
        var rotated = new ZitadelSealer(List.of(ZitadelSecret.of("b".repeat(32)), ZitadelSecret.of("a".repeat(32))));
        var changed = value.substring(0, value.length() - 2) + (value.endsWith("AA") ? "BB" : "AA");
        assertNull(sealer.open("session", changed));
        assertNull(rotated.open("attempt", value));
        assertNull(sealer("b".repeat(32)).open("session", value));
        assertNull(sealer.open("session", "%%"));
        var tampered = value.toCharArray();
        tampered[tampered.length / 2] = tampered[tampered.length / 2] == 'A' ? 'B' : 'A';
        for (var bad : List.of(new String(tampered), "", "!!", "AQ")) {
            assertNull(rotated.open("session", bad), bad);
        }
    }
}
