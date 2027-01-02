package com.zitadel.auth.testkit;

import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.io.IOException;
import java.time.Duration;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.List;

/**
 * Answers with the responses that a test queued, or sends to the transport that it wraps, and keeps the requests.
 * It can break the next calls.
 */
public final class ZitadelScriptedTransport implements ZitadelHttpClient {
    private final Deque<ZitadelHttpResponse> answers = new ArrayDeque<>();
    private final List<ZitadelHttpRequest> requests = new ArrayList<>();

    private final ZitadelHttpClient next;
    private int failures;

    public ZitadelScriptedTransport() {
        this(null);
    }

    public ZitadelScriptedTransport(ZitadelHttpClient next) {
        this.next = next;
    }

    public synchronized void failNext(int count) {
        failures = count;
    }

    public synchronized ZitadelScriptedTransport answer(ZitadelHttpResponse response) {
        answers.add(response);
        return this;
    }

    public synchronized List<ZitadelHttpRequest> requests() {
        return List.copyOf(requests);
    }

    @Override
    public synchronized ZitadelHttpResponse send(ZitadelHttpRequest request, Duration timeout) throws IOException {
        requests.add(request);
        if (failures > 0) {
            failures--;
            throw new IOException("scripted network failure");
        }
        ZitadelHttpResponse queued = answers.poll();
        if (queued != null) {
            return queued;
        }
        if (next == null) {
            throw new IOException("No answer is queued.");
        }
        return next.send(request, timeout);
    }
}
