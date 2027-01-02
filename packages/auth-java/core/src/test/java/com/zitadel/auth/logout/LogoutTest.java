package com.zitadel.auth.logout;

import com.zitadel.auth.port.ZitadelQuota;
import com.zitadel.auth.port.ZitadelAddOutcome;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelIdToken;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.session.ZitadelMemoryStore;
import com.zitadel.auth.session.ZitadelSessionIndex;
import com.zitadel.auth.session.ZitadelStoredSession;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.session.ZitadelUserSessionStore;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import com.zitadel.auth.testkit.ZitadelScriptedTransport;
import java.net.URI;
import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class LogoutTest {
    private static final String LOGOUT =
            "{\"cases\":[{\"name\":\"by session\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9" +
            "nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm" +
            "5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leG" +
            "FtcGxlLmNvbSIsImp0aSI6ImEiLCJzaWQiOiJzMSJ9.RTHbjq1B0HPReio4ytoRDGGOvxSskpwvefxOPUe44wf93agdRN5BbglCv" +
            "mjAtpdb8QsCKPUQNskZCnu2ItbscFOVdCH02umnfm9ZoAEbllIudvu2X8lGuFVkBSwVz79U4v7vR5tkU8nVNLzJ1IV-AKivUXpci" +
            "QSyqC18ZLMRjxdCWK10eZDYWRdGlZuAuuaGnUu1-1PGsgr2IsgvSTuDHeKXAxtl03UN1-OlKopm44x9KeWftFrElHU7sm89AgvWC" +
            "NSJVtKxC6dXfy_VMXht2otIprCMS6QfcBaWrqT6rD61LxpFppBSvg73yo4H-vo0kQtbN8rCjPWHG_g6a9Fcdw\",\"accepted\"" +
            ":true},{\"name\":\"by user, type JWT\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiS" +
            "ldUIn0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb" +
            "2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlL" +
            "mNvbSIsImp0aSI6ImIiLCJzdWIiOiJhZGEifQ.V4JmqHmeQjh6W7QMCZinsSqsZYUyc9JV2-zXTMg3_L7hXZ2aUQBFTuDVGpg3Lr" +
            "cymHTe1Gy7sZIU5DShNZe-fgoe18WPzuN0Yv500b9hqRUF2zfEfJaSukYi_N_7lmM8y-vO0mMP_zEgi0NKJTYAkRoHSJyBR_85GB" +
            "3fD9QR49p5DE7ZBJivgC-4zDosYumeQs87lkDxr0a--50j2q84pegTNGua2NAhykXBxJo30bcukso9GBOfKyVw9_vFGiuwuIvdUe" +
            "bre6dp4RWzYHO8jkRtOkJECiRJVnkUbYOcQSf9FAgzG3z_43DAurEqn5sSYDtsVf663Z2IkDQS8wRC3A\",\"accepted\":true" +
            "},{\"name\":\"no event\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ" +
            "9.eyJhdWQiOiJhcHAiLCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW" +
            "1wbGUuY29tIiwianRpIjoiYyIsInNpZCI6InMxIn0.aIxmOMgTq5K0VCozfLBe-OkgkNPXrkPASl0nY9vlZ9gu5-Zx9cOVYuOfQe" +
            "oCR7ylpkX2SE0EV4yTO-ZmPzwqSscnbuK0iVCoOTcAkyOBnTP5cinIBm8UXYVerOOEoeSXliiLMsV6EYZ5wVUynS1Ok2Z-dNGRSi" +
            "AeIbATQDmiUTUkvxbbGP3hwxCGMTXCGsnlblRGiwNT1aQp1mC55XVKY9-2eR3_t-Fkk16MFepx2S5MdbU2g7epY68irV91wyUvGB" +
            "Y3erwkI2TpzYWzU4l989CUoryAwxnoDPiVQSZ4-u5sBurwRHYvJr3obNuXsyoeSHl5vtaUpF7gaBA5rHWrhQ\",\"accepted\":" +
            "false},{\"name\":\"with nonce\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0" +
            "K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1" +
            "sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGx" +
            "lLmNvbSIsImp0aSI6ImQiLCJub25jZSI6Im4iLCJzaWQiOiJzMSJ9.HyEJX9SCDq4yhPtsTIVOqoEWw-wa4EhU0EsKnYJCSuPupM" +
            "qiUDNR0jXZyycG_c0rTt3apBI7LZ5K1obr9MxomWuITgn8rklsllWLmN5aIdIkMZjITmRi_5ExIRcEe4JqpyrXQUdGQMj5sipcPE" +
            "Bberqpm1wGnuZe54HR5K6yvxXxak4WUdBVHIRrWQt7QginuzvXzB_TMqq7S6Ftt6zIH8z9vCsYc1o9qSfu4EKPegeg9_23Hy2KO8" +
            "SSMFysFKE_eNs-NKyptz57IsMeDHKf738DtaCIq6s_R8BaTB-aaDkxYev03ysOAHwta_EaJEMTXIMpHfKY6bebAOpXb013HQ\"," +
            "\"accepted\":false},{\"name\":\"wrong audience\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiw" +
            "idHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJvdGhlciIsImV2ZW50cyI6eyJodHRwOi8vc2NoZW1hcy5vcGVuaWQubmV0L2V2ZW" +
            "50L2JhY2tjaGFubmVsLWxvZ291dCI6e319LCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly" +
            "96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiZSIsInNpZCI6InMxIn0.I-Ghm7aR4kWidOUlIvJwydrViKGSpriCJfCiGZ1mVZ" +
            "o5nIdRUJ1rZg-u5BHcXhJH_Eya2NpYotKGyQHYB6Hztz7CYPH1eMMZUCWD3xzPLmzrcn3yLDV8wCVMdLb9QyTpuIn02YBqWUQjqd" +
            "nCbAsIgjtgbWttFD77YFqiXJKTHXv2Ah2qO5bfIwsc-AoeIp9MfSuvWlGAhoys0yLQ47tMQ3wJDUXcHzfqtIldplAGfI3zy3kn7_" +
            "FdN1oD51VlR5TgEkpiqDm4zry80Y6-WKbnPyYPHbVphfGtfIgBSmKZEjD1dwGTVI9USMtuU38eWlyngPC1kxj2103C0E4QwfLVXQ" +
            "\",\"accepted\":false},{\"name\":\"wrong issuer\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIi" +
            "widHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVud" +
            "C9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZ" +
            "XZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImYiLCJzaWQiOiJzMSJ9.clydkLoJWL-_DEXBQZ_24AJS-KZFpi343EwmPogEQDXlBHtQ" +
            "dboGKQJ6slCu5xJq2WYU8_Q_X6E2eD4c92wkCezB6u85jCcYwSSwuic-ZYMF2YOmg_xAoK9kc0-YYNr6DuqYSi-MIBLnTBfWEAB4" +
            "58MsM1kjV3qWFJj31l4ZW8sw816-xUes_f_vO8ypOpCM-5MnKUe4GQEn_7MisN_cDk8w1gxSGLm3BLbxvksnDxOZFmGQ5sCoRTGl" +
            "c3LY7J30Y7zx-n-t51nCgV-EtM6wIwJhVB8_lNa8sbSPONLt7qWgA8dtxYR1qefSmM0tziMMnDcnjS5iBdYxmCngbcT9vw\",\"a" +
            "ccepted\":false},{\"name\":\"expired\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoib" +
            "G9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hh" +
            "bm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTYzMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5l" +
            "eGFtcGxlLmNvbSIsImp0aSI6ImciLCJzaWQiOiJzMSJ9.L0C6TWhY5iGs2K8Catd3B6g6KBo5JIkbSeVLVJdDGZOGcqWOtpUFCKQ" +
            "-bNMrSwoy_UijwLp0RxK8I1tiwul6daiRoDeEj8FPY016QUb3EOCy-7uonz4asq_JXLSsn5Q4Sabn05jrqmuayoI4cYYcwaweoCM" +
            "rqz1bIQGr8MV8tJWBQ22M2oDGf1hglNmvOZj5IJroTmvDYwuvIwrSWsMq7GgNHppjeYrbTv7snAugq39f6eYOZG5nFRyyU5oEaGl" +
            "ZyACU4UVX-ryfZU1bdprbsMFOuboJ3y1V-5B3aIBnBC6lJArpnXa01EjeF94jDiFkCiZcLxsXgBuvOOsfWKAHJg\",\"accepted" +
            "\":false},{\"name\":\"no token ID\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9n" +
            "b3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5" +
            "lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGF" +
            "tcGxlLmNvbSIsInNpZCI6InMxIn0.Ze1XbfiZEBccodCc7BeGomAng0o4flLv-A9BhkSqxUFzgn6YTJfpC97wPydz9B95Nn4LUOG" +
            "T0ZRyxQpRTpzEhrhF5DC-QzFsllTCCbNXd1BtZiVNXnmg6ksySF1jBWj22oFoFd01fOMGl6wRXC_wKhhFpES1ZBmrjto2oPc-TwP" +
            "D6AoW0IG5mMYcErxGIo6VKYwU-sJfCgqI5tktR4Na3IoB0lqBn9zP42sxKDhUvQ85m0e6Wctpy3Sv5JGUYKDLfWqjEMsXMU5ObNH" +
            "BGOwtc2Vb5gDQzyYicV-O8Z5CKgv-gmR4xYG1Og9ib1mBj4nqqUTT0XYspQu4CgXNtFRfpQ\",\"accepted\":false},{\"nam" +
            "e\":\"no user and no session\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K" +
            "2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1s" +
            "b2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxl" +
            "LmNvbSIsImp0aSI6ImgifQ.gvgS2FPIsW9-UywMx-E3ZaqE2ICGANOhMhHOh5BKPHNIdiqF7H1bwAl77od44LI8M-_dkBevWdRL5" +
            "KKLBTKroVT6ciWnphdDNbdDJYNdFiQse02_O9J3BZ6Mq4sBWuvYpcinaeO8YPLB4dcWoF78lkpNdJCiKScV2sLxVFr9sEECij2lJ" +
            "qCgkfxdLAWvvXz_CcdWN1C1OschaBLYWHqNao-UXZeP1q38MXbz5jQlQ8Bck06Ea68lR04NrzLX5XxO16hRjVYV3av17SnUbh5wO" +
            "DcJ2Hq65dXOiZV-jkKApybjlJZTZZOBjKrAqmKpsum_pKjD2aFye96tgmwkMg0v3A\",\"accepted\":false},{\"name\":\"" +
            "access token type\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQi" +
            "OiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwi" +
            "ZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6" +
            "ImkiLCJzaWQiOiJzMSJ9.iCnt7jkTrk0Sgviat4SxU4Ewe2i7HxgjS5V53sYVcEwFMiUMbrOVLXeGdXwg-MSq9fCFQ8Qku08QydW" +
            "eytMLWXSJyroKcJkl9ddMxkI7JrTY5AY16HFAEUwMSxShTkUsYE8IeYfpPCkiibE8MVEu-W5ufjoXIIFqWh1y2R8PAy0D1FZ5c15" +
            "kYngK5LLNQZIjfH_i5Cw-z76UJ0e4W3wiVX5z0FflnzZshSy03DUyPqzDMEbB2ljJVwe56GC59ZvR9BaQBxb6vRdYTBEnBLZ_a-Q" +
            "rh1NClfQk8MnC8BjlFHaIk0_iNkQGJzKtj6X70KHPwPoSDT7RAAWQKjERw_QFfg\",\"accepted\":false},{\"name\":\"wr" +
            "ong key\",\"token\":\"eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhc" +
            "HAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwI" +
            "joxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImsiL" +
            "CJzaWQiOiJzMSJ9.ClqV9bu5QwXiqGAWSrLWo9QEnyxF1ra8ZjF2ypd8Hdk2p4l58yjs95ZcFzxivwreQpcG8d3IlZyXlDDB1VMA" +
            "wfRmM1Ykzg0iTnigtUbkEr_e5Za9uLUyjuVu6kHC3bTQD8pXUs4pFa9jlwLZEHUYaV52R-Z1Rvg0C-9qye-0yJdNSbbgRr5GqrwQ" +
            "4mmaTRy8WBTRaCAj46k-UnIXnkTXJpedDm07zsVoFplBdt_9yV4krp3mGC3EilhsKc8APpvQUAdVzPlpgQ_K-RVkScU6j8Ju1GOo" +
            "fwEQY-dACr2WC8fzryGYRz-uyKbXQiLyElcz4Ks2evUfiq7JbuRxkbKqJQ\",\"accepted\":false}],\"clientId\":\"app" +
            "\",\"issuer\":\"https://zitadel.example.com\",\"jwks\":{\"keys\":[{\"use\":\"sig\",\"kty\":\"RSA\"," +
            "\"kid\":\"rsa-1\",\"alg\":\"RS256\",\"n\":\"nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-" +
            "I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXX" +
            "rJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5Iyfc" +
            "deHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q\",\"e\":\"AQA" +
            "B\"}]},\"now\":1800000000}";

    private static final String ISSUER = "https://id.example.com";
    private final com.zitadel.auth.jose.ZitadelPemSigner signer = TestKeys.signer();

    private final ZitadelFixedClock clock = new ZitadelFixedClock(10_000);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer(ISSUER, clock);
    private final ZitadelMemoryStore store = new ZitadelMemoryStore();
    private final ZitadelAuthConfig config = ZitadelAuthConfig.builder().issuer(ISSUER).clientId("app")
            .redirectUrl("https://app.example.com/auth/callback").secrets("0123456789abcdef0123456789abcdef")
            .lifetime(3600, 86400).build();
    private final ZitadelStoredSession source = new ZitadelStoredSession(store, new ZitadelSealer(config.secrets()),
            config.lifetime(), clock, true);
    private final ZitadelAuth auth;
    private final String cookie;

    LogoutTest() {
        issuer.answer("/.well-known/openid-configuration", 200, Json.write(Map.of("issuer", ISSUER, "token_endpoint",
                ISSUER + "/token", "authorization_endpoint", ISSUER + "/authorize", "jwks_uri", ISSUER + "/keys",
                "end_session_endpoint", ISSUER + "/logout", "revocation_endpoint", ISSUER + "/revoke")));
        issuer.answer("/revoke", 200, "{}");
        var jwk = new LinkedHashMap<>(signer.publicKey().jwk());
        jwk.put("alg", "ES256");
        issuer.answer("/keys", 200, Json.write(Map.of("keys", List.of(jwk))));
        auth = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(issuer).clock(clock).sessionSource(source)
                .build());
        cookie = source.save(session(null, Map.of())).get(0).split(";")[0];
    }

    private ZitadelUserSession session(String refresh, Map<ZitadelResourceUrl, ZitadelTokenSet> resources) {
        return ZitadelUserSession.builder().id("s1").userId("ada").serverSessionId("server-session-1")
                .tokens(new ZitadelTokenSet(ZitadelAccessToken.of("fake-access-token"), null,
                        refresh == null ? null : ZitadelRefreshToken.of(refresh), ZitadelIdToken.of("id-token"),
                        List.of()))
                .resourceTokens(resources).createdAt(clock.now()).lastUsed(clock.now()).clock(clock).build();
    }

    private boolean stored() {
        return store.read(ZitadelSessionId.of("s1")) != null;
    }

    private ZitadelHttpRequest request() {
        return ZitadelHttpRequest.get("https://app.example.com/logout").withHeader("cookie", cookie);
    }

    private static String stateOf(String location) {
        return Params.parse(URI.create(location).getRawQuery()).get("state");
    }

    private static ZitadelHttpRequest back(String state, String cookie) {
        var request = ZitadelHttpRequest.get("https://app.example.com/auth/logout/callback?state=" + state);
        return cookie == null ? request : request.withHeader("cookie", cookie);
    }

    private static ZitadelHttpRequest message(String token) {
        return ZitadelHttpRequest.of("POST", "https://app.example.com/auth/backchannel-logout")
                .withHeader("content-type", "application/x-www-form-urlencoded").withBody("logout_token=" + token);
    }

    private int post(Map<String, Object> changes, String type) {
        return postWithHeader(changes, Map.of("typ", type));
    }

    private int postWithHeader(Map<String, Object> changes, Map<String, Object> header) {
        Map<String, Object> claims = new LinkedHashMap<>(Map.of("iss", ISSUER, "sub", "ada", "aud", "app",
                "sid", "server-session-1", "jti", "1", "iat", 10_000, "exp", 10_600, "events",
                Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of())));
        changes.forEach((key, value) -> {
            if ("".equals(value)) {
                claims.remove(key);
            } else {
                claims.put(key, value);
            }
        });
        var token = header.isEmpty() ? untyped(claims) : new ZitadelJwt(clock).sign(claims, signer, header);
        return auth.logout().backChannel().receive(message(token)).status();
    }

    private String untyped(Map<String, Object> claims) {
        var key = signer.publicKey();
        Map<String, Object> head = new LinkedHashMap<>();
        head.put("alg", key.algorithm());
        if (key.keyId() != null) {
            head.put("kid", key.keyId().value());
        }
        String input = Bytes.base64Url(Json.write(head)) + "." + Bytes.base64Url(Json.write(claims));
        return input + "." + Bytes.base64Url(signer.sign(Bytes.utf8(input)));
    }

    @Nested
    class StartAndFinish {
        @Test
        void clearsTheCookieAlsoWhenTheMetadataCannotBeRead() {
            issuer.answer("/.well-known/openid-configuration", 500, "{}");
            var redirect = auth.logout().start(request(), new ZitadelLogoutStartOptions("/bye", false));
            assertEquals("/bye", redirect.location());
            assertTrue(redirect.cookies().get(0).contains("Max-Age=0"));
        }

        @Test
        void endsTheSessionAndSendsTheUserToTheServer() {
            var redirect = auth.logout().start(request(), new ZitadelLogoutStartOptions("/bye", false));
            var location = URI.create(redirect.location());
            assertEquals("/logout", location.getPath());
            assertEquals("https://app.example.com/auth/logout/callback",
                    Params.parse(location.getRawQuery()).get("post_logout_redirect_uri"));
            assertFalse(stored());
            assertTrue(redirect.cookies().get(0).contains("Max-Age=0"));
            var finished = auth.logout().finish(back(stateOf(redirect.location()),
                    redirect.cookies().get(1).split(";")[0]));
            assertEquals("/bye", finished.location());
        }

        @Test
        void keepsADotInTheReturnAddress() {
            var redirect = auth.logout().start(request(), new ZitadelLogoutStartOptions("/bye.html", false));
            var finished = auth.logout().finish(back(stateOf(redirect.location()),
                    redirect.cookies().get(1).split(";")[0]));
            assertEquals("/bye.html", finished.location());
        }

        @Test
        void refusesAReturnWithAWrongState() {
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID, assertThrows(ZitadelAuthException.class,
                    () -> auth.logout().finish(back("x", null))).code());
        }

        @ParameterizedTest
        @ValueSource(strings = {"shorter", "longer", "in another case"})
        void refusesAStateThatIs(String change) {
            var redirect = auth.logout().start(request(), ZitadelLogoutStartOptions.none());
            var state = stateOf(redirect.location());
            var changed = switch (change) {
                case "shorter" -> state.substring(1);
                case "longer" -> state + "x";
                default -> state.toUpperCase(Locale.ROOT);
            };
            var cookie = redirect.cookies().get(1).split(";")[0];
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID, assertThrows(ZitadelAuthException.class,
                    () -> auth.logout().finish(back(changed, cookie))).code());
        }

        @Test
        void isRefusedWhenTheApplicationDidNotSealIt() {
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID, assertThrows(ZitadelAuthException.class,
                    () -> auth.logout().finish(back("x", "__Host-zitadel-logout=x./bye"))).code());
        }

        @Test
        void sendsTheIdTokenAndCancelsTheRefreshToken() {
            var redirect = auth.logout().start(request(), new ZitadelLogoutStartOptions(null, true));
            assertEquals("id-token", Params.parse(URI.create(redirect.location()).getRawQuery()).get("id_token_hint"));
            assertTrue(issuer.requests().stream().anyMatch(r -> r.url().getPath().equals("/revoke")));
        }
    }

    @Nested
    class RevocationSkipsAResourceWithoutAToken {
        @Test
        void endsTheLocalSessionAlsoWhenATokenCannotBeCancelled() {
            issuer.answer("/revoke", 500, "{}");
            auth.logout().start(request(), new ZitadelLogoutStartOptions(null, true));
            assertFalse(stored());
        }

        @Test
        void cancelsTheTokensOfEachResourceAndSkipsOneWithoutAToken() {
            source.save(session("refresh", Map.of(ZitadelResourceUrl.of("https://orders.example.com"),
                    new ZitadelTokenSet(ZitadelAccessToken.of("orders-token"), null, null, null, List.of()))));
            auth.logout().start(request(), new ZitadelLogoutStartOptions(null, true));
            var revoked = issuer.requests().stream().filter(r -> r.url().getPath().equals("/revoke"))
                    .map(r -> Params.parse(r.text()).get("token")).toList();
            assertEquals(List.of("refresh", "fake-access-token", "orders-token"), revoked);
        }
    }

    @Nested
    class StartWithoutSessionAndForeignReturn {
        @Test
        void goesToTheReturnPageWithoutASession() {
            var bare = ZitadelHttpRequest.get("https://app.example.com/");
            var redirect = auth.logout().start(bare, new ZitadelLogoutStartOptions("/bye", false));
            assertEquals("/bye", redirect.location());
            assertTrue(redirect.cookies().isEmpty());
        }

        @Test
        void doesNotReturnToAForeignAddress() {
            var bare = ZitadelHttpRequest.get("https://app.example.com/");
            var away = new ZitadelLogoutStartOptions("https://evil.example.com", false);
            assertEquals("/", auth.logout().start(bare, away).location());
        }
    }

    @ParameterizedTest
    @CsvSource(delimiter = '|', value = {
        "/orders?page=2|/orders?page=2", "/|/", "//evil.example.com|/", "/\\evil.example.com|/",
        "/%2F%2Fevil.example.com|/", "/%5Cevil.example.com|/", "https://evil.example.com/a|/",
        "javascript:alert(1)|/", "orders|/"
    })
    void returnsFrom(String returnTo, String location) {
        var bare = ZitadelHttpRequest.get("https://app.example.com/logout");
        assertEquals(location, auth.logout().start(bare, new ZitadelLogoutStartOptions(returnTo, false)).location());
    }

    @Nested
    class BackChannel {
        @Test
        void acceptsOnlyOneOfTwoEqualMessagesAtTheSameMoment() {
            var token = new ZitadelJwt(clock).sign(Map.of("iss", ISSUER, "sub", "ada", "aud", "app", "sid",
                    "server-session-1", "jti", "race", "iat", 10_000, "exp", 10_600, "events",
                    Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of())), signer,
                    Map.of("typ", "logout+jwt"));
            var statuses = java.util.stream.IntStream.range(0, 2).parallel()
                    .mapToObj(i -> auth.logout().backChannel().receive(message(token)).status())
                    .sorted().toList();
            assertEquals(List.of(200, 400), statuses);
        }

        @Test
        void backChannelTypeIsOptional() {
            var claims = Map.<String, Object>of("iss", ISSUER, "sub", "ada", "aud", "app", "jti", "9", "iat", 10_000,
                    "exp", 10_600, "events", Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of()));
            var receiver = auth.logout().backChannel();
            var wrong = new ZitadelJwt(clock).sign(claims, signer, Map.of("typ", "at+jwt"));
            assertEquals(400, receiver.receive(message(wrong)).status());
            var upper = new ZitadelJwt(clock).sign(claims, signer, Map.of("typ", "application/LOGOUT+JWT"));
            assertEquals(200, receiver.receive(message(upper)).status());
            var none = new java.util.HashMap<String, Object>();
            none.put("typ", null);
            var other = new java.util.HashMap<>(claims);
            other.put("jti", "10");
            assertEquals(400, receiver.receive(message(new ZitadelJwt(clock).sign(other, signer, none))).status());
        }

        @Test
        void acceptsTheSameMessageAgainAfterAFailedDelete() {
            var fail = new java.util.concurrent.atomic.AtomicBoolean(true);
            var failing = (ZitadelUserSessionStore) java.lang.reflect.Proxy.newProxyInstance(
                    getClass().getClassLoader(),
                    new Class<?>[] {ZitadelUserSessionStore.class, ZitadelSessionIndex.class},
                    (proxy, method, arguments) -> {
                        if (method.getName().startsWith("deleteBy") && fail.getAndSet(false)) {
                            throw new IllegalStateException("down");
                        }
                        return method.invoke(store, arguments);
                    });
            var other = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(issuer).clock(clock)
                    .sessionSource(new ZitadelStoredSession(failing, new ZitadelSealer(config.secrets()),
                            config.lifetime(), clock, true))
                    .build());
            var token = new ZitadelJwt(clock).sign(Map.of("iss", ISSUER, "sub", "ada", "aud", "app", "jti", "1", "iat",
                    10_000, "exp", 10_600, "events",
                    Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of())), signer, Map.of());
            assertEquals(503, other.logout().backChannel().receive(message(token)).status());
            clock.advance(java.time.Duration.ofSeconds(2));
            assertEquals(200, other.logout().backChannel().receive(message(token)).status());
            assertFalse(stored());
        }

        @Test
        void backChannelEventIsAnObject() {
            String event = "http://schemas.openid.net/event/backchannel-logout";
            assertEquals(400, post(Map.of("events", List.of(event)), "logout+jwt"));
            assertEquals(400, post(Map.of("events", Map.of(event, "yes")), "logout+jwt"));
            assertTrue(stored());
        }

        @Test
        void backChannelMarksTheMessageBeforeItEndsSessions() {
            var taken = new ZitadelCache() {
                @Override
                public String get(String key) {
                    return null;
                }

                @Override
                public void put(String key, String value, long lifeSeconds) {
                }

                @Override
                public boolean addIfAbsent(String key, long lifeSeconds) {
                    return false;
                }

                @Override
                public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
                    return ZitadelAddOutcome.PRESENT;
                }
            };
            var other = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(issuer).clock(clock)
                    .sessionSource(source).cache(taken).build());
            var token = new ZitadelJwt(clock).sign(Map.of("iss", ISSUER, "sub", "ada", "aud", "app", "jti", "1", "iat",
                    10_000, "exp", 10_600, "events",
                    Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of())), signer, Map.of());
            assertEquals(400, other.logout().backChannel().receive(message(token)).status());
            assertTrue(stored());
        }

        @Test
        void keepsTheSameMessageIdOfTwoIssuersApart() {
            String otherIssuer = "https://other.example.com";
            var cache = new com.zitadel.auth.port.ZitadelMemoryCache(1000, clock);
            var otherFake = new ZitadelFakeIssuer(otherIssuer, clock);
            var otherConfig = ZitadelAuthConfig.builder().issuer(otherIssuer).clientId("app")
                    .redirectUrl("https://app.example.com/auth/callback").secrets("0123456789abcdef0123456789abcdef")
                    .lifetime(3600, 86400).build();
            var first = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(issuer).clock(clock)
                    .sessionSource(source).cache(cache).build());
            var second = new ZitadelAuth(otherConfig, ZitadelAuthOptions.builder().http(otherFake).clock(clock)
                    .sessionSource(source).cache(cache).build());
            var events = Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of());
            var fromFirst = new ZitadelJwt(clock).sign(Map.of("iss", ISSUER, "sub", "ada", "aud", "app", "jti", "7",
                    "iat", 10_000, "exp", 10_600, "events", events), signer, Map.of("typ", "logout+jwt"));
            var fromSecond = otherFake.sign(Map.of("sub", "ada", "aud", "app", "jti", "7", "iat", 10_000, "exp",
                    10_600, "events", events), Map.of("typ", "logout+jwt"));
            assertEquals(200, first.logout().backChannel().receive(message(fromFirst)).status());
            assertEquals(200, second.logout().backChannel().receive(message(fromSecond)).status());
            assertEquals(400, first.logout().backChannel().receive(message(fromFirst)).status());
        }

        private static final String LOGOUT_EVENT = "http://schemas.openid.net/event/backchannel-logout";

        @ParameterizedTest
        @ValueSource(strings = {"JWT", "logout+jwt"})
        void endsTheSessionsForATokenOfType(String type) {
            assertEquals(200, post(Map.of(), type));
            assertFalse(stored());
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "a nonce", "no event", "an event that is no object", "an event that is a list", "no jti",
            "no subject or session", "another audience"
        })
        void refusesATokenWith(String flaw) {
            Map<String, Object> changes = switch (flaw) {
                case "a nonce" -> Map.of("nonce", "n");
                case "no event" -> Map.of("events", Map.of());
                case "an event that is no object" -> Map.of("events", Map.of(LOGOUT_EVENT, "yes"));
                case "an event that is a list" -> Map.of("events", Map.of(LOGOUT_EVENT, List.of()));
                case "no jti" -> Map.of("jti", "");
                case "no subject or session" -> Map.of("sid", "", "sub", "");
                default -> Map.of("aud", "x");
            };
            assertEquals(400, post(changes, "logout+jwt"));
            assertTrue(stored());
        }

        @ParameterizedTest
        @CsvSource({"no type,200", "a type in another case,200", "a type that is no text,400", "another type,400"})
        void answersATokenWith(String flaw, int status) {
            Map<String, Object> header = switch (flaw) {
                case "no type" -> Map.of();
                case "a type in another case" -> Map.of("typ", "Logout+JWT");
                case "a type that is no text" -> Map.of("typ", 5);
                default -> Map.of("typ", "at+jwt");
            };
            assertEquals(status, postWithHeader(Map.of(), header));
        }

        @Test
        void refusesARepeatedMessageAndAnotherMethod() {
            assertEquals(200, post(Map.of(), "JWT"));
            assertEquals(400, post(Map.of(), "JWT"));
            assertEquals(405, auth.logout().backChannel()
                    .receive(ZitadelHttpRequest.get("https://app.example.com/auth/backchannel-logout")).status());
        }

        @Test
        void refusesTextThatIsNoToken() {
            assertEquals(400, auth.logout().backChannel().receive(message("nonsense")).status());
        }

        @Test
        void refusesABodyOfMoreThan1MiB() {
            assertEquals(400, post(Map.of("padding", "a".repeat(1 << 20)), "logout+jwt"));
            assertTrue(stored());
        }
    }

    @Test
    void hasNoBackChannelWithTheCookieSession() {
        var cookies = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(issuer).build());
        var error = assertThrows(ZitadelAuthException.class, () -> cookies.logout().backChannel());
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
    }

    @Nested
    class AHostedLogoutClearsTheCookieWhenTheServerIsDown {
        @Test
        void goesToTheReturnPage() {
            var hosted = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(ISSUER).projectId("abc").projectSecret("x")
                    .defaultReturnTo("/bye").build(), ZitadelAuthOptions.builder().http((request, timeout) -> {
                        throw new java.io.IOException("down");
                    }).build());
            var redirect = hosted.logout().start(ZitadelHttpRequest.of("POST", "https://app.example.com/auth/logout")
                    .withHeader("cookie", "__Host-zitadel_session_abc=tok"), ZitadelLogoutStartOptions.none());
            assertEquals("/bye", redirect.location());
            assertEquals(List.of("__Host-zitadel_session_abc=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"),
                    redirect.cookies());
        }
    }

    @Test
    void logoutVectors() {
        var file = Json.object(LOGOUT);
        String issuer = Json.text(file.get("issuer"));
        var clock = new ZitadelFixedClock(((Number) file.get("now")).longValue());
        for (var one : Json.list(file.get("cases"))) {
            Map<String, Object> c = Json.map(one);
            var http = new ZitadelScriptedTransport()
                    .answer(ZitadelHttpResponse.json(200, Json.write(java.util.Map.of("issuer", issuer,
                            "token_endpoint", issuer + "/token", "jwks_uri", issuer + "/keys"))))
                    .answer(ZitadelHttpResponse.json(200, Json.write(file.get("jwks"))));
            var config = ZitadelAuthConfig.builder().issuer(issuer).clientId(Json.text(file.get("clientId")))
                    .redirectUrl("https://app.example.com/auth/callback")
                    .secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400).build();
            var auth = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(http).clock(clock)
                    .sessionSource(new ZitadelStoredSession(new ZitadelMemoryStore(),
                            new com.zitadel.auth.credential.ZitadelSealer(config.secrets()), config.lifetime(), clock,
                            true))
                    .build());
            var response = auth.logout().backChannel().receive(
                    ZitadelHttpRequest.of("POST", "https://app.example.com/auth/backchannel-logout")
                            .withHeader("content-type", "application/x-www-form-urlencoded")
                            .withBody("logout_token=" + c.get("token")));
            assertEquals(Boolean.TRUE.equals(c.get("accepted")), response.status() == 200,
                    Json.text(c.get("name")));
        }
    }
}
