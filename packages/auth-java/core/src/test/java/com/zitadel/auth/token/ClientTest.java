package com.zitadel.auth.token;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.proof.ZitadelDPoPSender;
import com.zitadel.auth.proof.ZitadelProofSender;
import java.io.IOException;
import java.time.Duration;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import org.junit.jupiter.api.Test;

class ClientTest {
    private static final Duration T = Duration.ofSeconds(1);
    private static final ZitadelTokenSource SOURCE = () -> ZitadelAccessToken.of("at");
    private static final ZitadelHttpClient ECHO = (request, timeout) -> ZitadelHttpResponse.of(200,
            String.valueOf(request.header("authorization")));

    @Test
    void refusesPlainHttpAndKeepsOtherOriginsWithoutAToken() throws IOException {
        var client = new ZitadelAuthorizedClient(SOURCE, ECHO);
        assertEquals("Bearer at", client.send(ZitadelHttpRequest.get("https://api.example.com/"), T).text());
        assertEquals("null", client.send(ZitadelHttpRequest.get("https://other.example.com/"), T).text());
        var fresh = new ZitadelAuthorizedClient(SOURCE, ECHO);
        var error = assertThrows(ZitadelAuthException.class,
                () -> fresh.send(ZitadelHttpRequest.get("http://api.example.com"), T));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        assertEquals("resource", error.field());
    }

    @Test
    void neverSendsTheTokenToAnotherOrigin() throws IOException {
        var client = new ZitadelAuthorizedClient(SOURCE, ECHO, "https://api.example.com");
        assertEquals("null", client.send(ZitadelHttpRequest.get("https://evil.example.com/"), T).text());
    }

    @Test
    void appliesAProof() throws IOException {
        var client = new ZitadelAuthorizedClient(SOURCE,
                (request, timeout) -> ZitadelHttpResponse.of(200, String.valueOf(request.header("dpop"))),
                new ZitadelDPoPSender(TestKeys.signer()), List.of());
        assertNotEquals("null", client.send(ZitadelHttpRequest.get("https://api.example.com/"), T).text());
    }

    @Test
    void addsTheProofOfTheApplicationToAnAuthorizedFetch() throws IOException {
        ZitadelTokenSource withProof = new ZitadelTokenSource() {
            @Override
            public ZitadelAccessToken token() {
                return ZitadelAccessToken.of("t");
            }

            @Override
            public ZitadelProofSender proof() {
                return new ZitadelDPoPSender(TestKeys.signer());
            }
        };
        var client = new ZitadelAuthorizedClient(withProof,
                (request, timeout) -> ZitadelHttpResponse.of(200, String.valueOf(request.header("dpop"))),
                null, List.of("https://api.example.com"));
        assertNotEquals("null", client.send(ZitadelHttpRequest.get("https://api.example.com/"), T).text());
    }

    private static ZitadelHttpClient nonceApi(List<String> seen) {
        return (request, timeout) -> {
            var proof = ZitadelJwt.peek(request.header("dpop"));
            if (!"DPoP at".equals(request.header("authorization")) || proof.text("ath") == null) {
                return ZitadelHttpResponse.of(418);
            }
            seen.add(proof.text("jti"));
            if (!"n-1".equals(proof.text("nonce")) || request.url().getPath().equals("/always")) {
                return ZitadelHttpResponse.of(401).withHeader("dpop-nonce", "n-1")
                        .withHeader("www-authenticate", "DPoP error=\"use_dpop_nonce\", algs=\"ES256\"");
            }
            return ZitadelHttpResponse.of(200, request.text());
        };
    }

    @Test
    void learnsTheNonceSendsTheBodyAgainAndKeepsTheNonce() throws IOException {
        var seen = new ArrayList<String>();
        var client = new ZitadelAuthorizedClient(SOURCE, nonceApi(seen), new ZitadelDPoPSender(TestKeys.signer()),
                List.of());
        var request = ZitadelHttpRequest.of("POST", "https://api.example.com/").withBody("order");
        var first = client.send(request, T);
        assertEquals(200, first.status());
        assertEquals("order", first.text());
        assertEquals(2, seen.size());
        assertEquals(200, client.send(request, T).status());
        assertEquals(3, seen.size());
        assertEquals(seen.size(), new HashSet<>(seen).size(), "a proof was used twice");
    }

    @Test
    void triesOnlyOnceMore() throws IOException {
        var seen = new ArrayList<String>();
        var client = new ZitadelAuthorizedClient(SOURCE, nonceApi(seen), new ZitadelDPoPSender(TestKeys.signer()),
                List.of());
        var always = client.send(ZitadelHttpRequest.of("POST", "https://api.example.com/always").withBody("o"), T);
        assertEquals(401, always.status());
        assertEquals(2, seen.size());
    }

    @Test
    void sendsNeitherTheTokenNorAProofThere() throws IOException {
        var client = new ZitadelAuthorizedClient(SOURCE,
                (request, timeout) -> ZitadelHttpResponse.of(200,
                        String.valueOf(request.header("authorization")) + request.header("dpop")),
                new ZitadelDPoPSender(TestKeys.signer()), List.of("https://api.example.com"));
        assertEquals("nullnull", client.send(ZitadelHttpRequest.get("https://other.example.com/"), T).text());
    }
}
