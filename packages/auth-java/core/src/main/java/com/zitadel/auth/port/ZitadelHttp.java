package com.zitadel.auth.port;

import java.io.IOException;
import java.time.Duration;

/**
 * Sends one request. It must not follow redirects, because a request may carry a token, and it must
 * fail for an answer larger than one megabyte.
 */
@FunctionalInterface
public interface ZitadelHttp {
    int MAX_ANSWER = 1024 * 1024;

    ZitadelHttpResponse send(ZitadelHttpRequest request, Duration timeout) throws IOException;
}
