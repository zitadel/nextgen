package com.zitadel.auth.guard;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.failure.ZitadelProblem;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** The request is refused. {@code problem} and {@code cause} may be null. */
public record ZitadelRefuse(int status, ZitadelErrorCode code, Map<String, List<String>> headers,
        ZitadelProblem problem, Throwable cause) implements ZitadelGuardResult {
    public static ZitadelRefuse of(int status, ZitadelErrorCode code) {
        return of(status, code, List.of(), Map.of(), false, null);
    }

    public static ZitadelRefuse of(int status, ZitadelErrorCode code, List<ZitadelChallenge> challenges,
            Map<String, String> headers, boolean problemDetails, Throwable cause) {
        Map<String, List<String>> out = new LinkedHashMap<>();
        headers.forEach((name, value) -> out.put(name, new ArrayList<>(List.of(value))));
        for (ZitadelChallenge challenge : challenges) {
            out.computeIfAbsent("www-authenticate", k -> new ArrayList<>()).add(challenge.toString());
        }
        return new ZitadelRefuse(status, code, out,
                problemDetails ? new ZitadelProblem(code.wire(), status) : null, cause);
    }

    /** The refusal of a library error; any other error is thrown again. */
    public static ZitadelRefuse from(RuntimeException error, boolean problemDetails) {
        if (!(error instanceof ZitadelAuthException auth)) {
            throw error;
        }
        return auth.temporary()
                ? of(auth.httpStatus() == 429 ? 429 : 503, auth.code(), List.of(), Map.of("retry-after", "5"),
                        problemDetails, auth)
                : of(auth.httpStatus(), auth.code(), List.of(), Map.of(), problemDetails, auth);
    }

    public ZitadelHttpResponse toResponse() {
        ZitadelHttpResponse response = problem != null ? problem.toResponse()
                : ZitadelHttpResponse.of(status < 400 ? 500 : status);
        for (var header : headers.entrySet()) {
            for (String value : header.getValue()) {
                response = response.addHeader(header.getKey(), value);
            }
        }
        return response;
    }

    @Override
    public String kind() {
        return "refuse";
    }
}
