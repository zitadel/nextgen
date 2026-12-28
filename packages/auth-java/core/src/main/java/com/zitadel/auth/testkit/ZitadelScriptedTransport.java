package com.zitadel.auth.testkit;

import com.zitadel.auth.port.ZitadelHttp;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.io.IOException;
import java.time.Duration;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.List;

/** Answers with the responses that a test queued, and keeps the requests. */
public final class ZitadelScriptedTransport implements ZitadelHttp {
    private final Deque<ZitadelHttpResponse> answers = new ArrayDeque<>();
    private final List<ZitadelHttpRequest> requests = new ArrayList<>();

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
        ZitadelHttpResponse next = answers.poll();
        if (next == null) {
            throw new IOException("No answer is queued.");
        }
        return next;
    }
}
