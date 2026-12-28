package com.zitadel.auth.jaxrs;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.webhook.ZitadelWebhookVerifier;
import jakarta.ws.rs.container.ContainerRequestContext;
import jakarta.ws.rs.container.ContainerRequestFilter;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.util.Arrays;

/**
 * Lets a webhook call through only if its signature is valid. The resource reads the verified body, which is the
 * decrypted one if the verifier decrypts. Register it for the webhook resources only.
 */
public class ZitadelWebhookFilter implements ContainerRequestFilter {
    private static final int BODY = 1024 * 1024;

    private final ZitadelWebhookVerifier verifier;
    private final int bodyLimit;

    public ZitadelWebhookFilter(ZitadelWebhookVerifier verifier) {
        this(verifier, BODY);
    }

    /** {@code bodyLimit} is the one of the options of the verifier, if that is more than 1 MiB. */
    public ZitadelWebhookFilter(ZitadelWebhookVerifier verifier, int bodyLimit) {
        this.verifier = verifier;
        this.bodyLimit = bodyLimit;
    }

    @Override
    public void filter(ContainerRequestContext context) throws IOException {
        ZitadelHttpRequest found = ZitadelJaxRs.request(context, bodyLimit);
        byte[] body;
        try {
            body = verifier.verify(found);
        } catch (ZitadelAuthException e) {
            context.abortWith(ZitadelJaxRs.response(ZitadelRefuse.from(e, false).toResponse()));
            return;
        }
        context.setEntityStream(new ByteArrayInputStream(body));
        if (!Arrays.equals(body, found.body())) {
            context.getHeaders().putSingle("content-type", "application/json");
            context.getHeaders().remove("content-length");
        }
    }
}
