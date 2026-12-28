package com.zitadel.client.api.options

import com.zitadel.client.model.SchemaExpand

/**
 * Options for the listPlatformSchemas operation.
 */
class ListPlatformSchemasOptions(
    /** Maximum number of items to return. */
    val limit: Long? = null,
    /** Token for fetching the next page of results. Obtain this value from `next_page_token` in the previous response. Omit to start from the beginning. Its format is opaque and may change between releases. */
    val pageToken: String? = null,
    /** The type of object of the schema to filter by. */
    val objectType: String? = null,
    /** Which revisions to return. Schemas are immutable and versioned by URL, so editing one creates a new revision that shares its `objectType`.  `all` (the default) returns every revision: the full history an export, an audit or a GitOps diff needs. `latest` returns the newest revision of each `objectType`, which is one entry per schema.  A schema stored without an `objectType` is a revision of nothing, and is returned by both.  A `page_token` is bound to the mode it was issued in and is rejected by the other. */
    val revisions: String? = null,
    /** The kind of schema to filter by, read from the stored document's `kind` property.  `schema-url` is not a kind: it discriminates the create request body, not a stored schema. A schema registered by URL is stored as whatever document the URL served, and declares its own kind.  A schema stored without its document being parsed has no kind that could be read, and is excluded from every filtered result. */
    val kind: String? = null,
    /** Extra fields to add onto each returned schema. */
    val expand: Set<SchemaExpand>? = null,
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
) {
    /**
     * Returns a copy of these options with the given values: every parameter, the timeout, the retry
     * count, the headers, the raw query, the raw body, the omitted headers, the request URL and the retry
     * decision keep the value they have here unless a new one is passed. A paged list uses it to send each
     * page with its own cursor and leaves the caller's options untouched.
     */
    internal fun copy(
        limit: Long? = this.limit,
        pageToken: String? = this.pageToken,
        objectType: String? = this.objectType,
        revisions: String? = this.revisions,
        kind: String? = this.kind,
        expand: Set<SchemaExpand>? = this.expand,
        timeout: Long? = this.timeout,
        headers: Map<String, String>? = this.headers,
        maxRetries: Int? = this.maxRetries,
        rawQuery: String? = this.rawQuery,
        rawBody: Map<String, Any?>? = this.rawBody,
        omitHeaders: List<String>? = this.omitHeaders,
        requestUrl: String? = this.requestUrl,
        shouldRetry: ((com.zitadel.client.RetryInfo, Boolean) -> Boolean)? = this.shouldRetry,
    ): ListPlatformSchemasOptions =
        ListPlatformSchemasOptions(
            limit = limit,
            pageToken = pageToken,
            objectType = objectType,
            revisions = revisions,
            kind = kind,
            expand = expand,
            timeout = timeout,
            headers = headers,
            maxRetries = maxRetries,
            rawQuery = rawQuery,
            rawBody = rawBody,
            omitHeaders = omitHeaders,
            requestUrl = requestUrl,
            shouldRetry = shouldRetry,
        )
}
