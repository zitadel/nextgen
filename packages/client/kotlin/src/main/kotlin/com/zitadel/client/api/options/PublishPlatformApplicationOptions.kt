package com.zitadel.client.api.options

/**
 * Options for the publishPlatformApplication operation.
 */
class PublishPlatformApplicationOptions(
    /** Optional. Send a key to retry the call safely, for example after its response was lost. A key is kept per project for 24 hours from the first request. A retry does not extend this time.  A retry with the same key and body writes no revision. It returns the first request's status, the application at its newest revision, and a new secret for each client the first request created. The secrets those clients held before stop working, including the ones the first response returned. A retry that replaces a secret fires the `application.client_secret.rotated` webhook.  Two bodies are the same when they hold the same JSON. Whitespace, the order of keys and the escaping of strings do not count. A field that is left out and the same field sent with its default value make two different bodies.  The same key with another body is refused with `app.idempotency_key_reused`. After 24 hours, the same key is handled like a new key. An empty key is handled like no key. Without a key, every call creates a revision. */
    val idempotencyKey: String? = null,
    /**
     * The end-to-end timeout of this call in milliseconds, in place of the client's
     * `TransportOptions.timeout`; null keeps the client's setting.
     */
    val timeout: Long? = null,
    /**
     * Headers sent with this call only; one replaces any header of the same name set
     * elsewhere. Null sends none.
     */
    val headers: Map<String, String>? = null,
    /**
     * How many times this call is sent again after a retryable failure, in place of the
     * client's `TransportOptions.maxRetries`; `0` disables retries and null keeps the
     * client's setting.
     */
    val maxRetries: Int? = null,
    /**
     * Query text appended after the encoded query parameters exactly as written, for a parameter
     * the specification does not declare. It may hold only URL query characters and complete
     * percent-encodings.
     */
    val rawQuery: String? = null,
    /**
     * A field the specification does not declare, sent in the JSON object body of this call: it is
     * merged into the top level after the documented properties, in the order of the map, and a key
     * named like a documented property replaces its value. An operation with no request body sends it
     * as the whole body; a body that is not a JSON object refuses the call.
     */
    val rawBody: Map<String, Any?>? = null,
    /**
     * The names of default headers to leave out of this call: it is sent as if neither the
     * configuration nor the transport options held a header of these names, in any case. A header the
     * call sets itself, and the credential of the client, are still sent. A name that no default header
     * has does nothing.
     */
    val omitHeaders: List<String>? = null,
    /**
     * An absolute `http` or `https` URL that the server returned, such as a saved link or a delta link,
     * to send this call to; the typed result of the operation is still returned. The URL takes the place
     * of the base URL, the path and the documented query, so the path and query arguments of the call are
     * not sent. The credential of the client is sent only when the URL has the origin (scheme, host and
     * port) of the base URL. On a `Pages` method the URL is the first page.
     */
    val requestUrl: String? = null,
    /**
     * Decides for this call only whether a failed attempt is sent again. It is asked before each
     * retry that is still possible, with the attempt that failed and whether the SDK would retry it
     * by its own rule, and its answer decides: `false` stops, `true` retries. It is not asked when no
     * retry is left, when the body can be sent only once, when the timeout leaves no time for the
     * wait, or after a timeout or a 401. What it throws ends the call. Null keeps the SDK's own rule.
     */
    val shouldRetry: ((com.zitadel.client.RetryInfo, Boolean) -> Boolean)? = null,
)
