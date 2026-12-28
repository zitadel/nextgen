package com.zitadel.client.api.options;

import java.util.List;
import java.util.Map;
import java.util.Set;
import javax.annotation.Nullable;

/**
 * Options for the createPlatformUser operation.
 */
public final class CreatePlatformUserOptions {
    @Nullable private String teamId;
    @Nullable private String lifecycleOwnerTeamId;
    @Nullable private Integer timeout;
    @Nullable private Integer maxRetries;
    @Nullable private java.util.function.BiPredicate<com.zitadel.client.RetryInfo, Boolean> shouldRetry;
    @Nullable private Map<String, String> headers;
    @Nullable private String rawQuery;
    @Nullable private Map<String, Object> rawBody;
    @Nullable private List<String> omitHeaders;
    @Nullable private String requestUrl;

    /**
     * Creates an options instance with the required parameters.
     *
     */
    public CreatePlatformUserOptions() {
    }

    /**
     * Sets the {@code teamId} parameter.
     *
     * <p>Adds the new user to this team: creating the user also creates an active membership in it. Omit it to create a user with no memberships. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists. The team must be active, or the request answers `400`.  This is team membership, not lifecycle ownership. It does not decide who may deprovision the user, and the created user stays self-owned unless `lifecycle_owner_team_id` names a team. The owning team is reported on reads as `metadata.lifecycle_owner_team_id`.  The team also scopes team-unique attributes for this create: an attribute the schema marks unique per team is checked against this team's members.
     *
     * @param teamId Adds the new user to this team: creating the user also creates an active membership in it. Omit it to create a user with no memberships. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists. The team must be active, or the request answers `400`.  This is team membership, not lifecycle ownership. It does not decide who may deprovision the user, and the created user stays self-owned unless `lifecycle_owner_team_id` names a team. The owning team is reported on reads as `metadata.lifecycle_owner_team_id`.  The team also scopes team-unique attributes for this create: an attribute the schema marks unique per team is checked against this team's members.
     * @return this options instance for chaining
     */
    public CreatePlatformUserOptions teamId(String teamId) {
        this.teamId = teamId;
        return this;
    }

    /**
     * Returns the {@code teamId} parameter.
     *
     * <p>Adds the new user to this team: creating the user also creates an active membership in it. Omit it to create a user with no memberships. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists. The team must be active, or the request answers `400`.  This is team membership, not lifecycle ownership. It does not decide who may deprovision the user, and the created user stays self-owned unless `lifecycle_owner_team_id` names a team. The owning team is reported on reads as `metadata.lifecycle_owner_team_id`.  The team also scopes team-unique attributes for this create: an attribute the schema marks unique per team is checked against this team's members.
     *
     * @return the {@code teamId} parameter, or {@code null} if unset
     */
    @Nullable
    public String teamId() {
        return teamId;
    }

    /**
     * Sets the {@code lifecycleOwnerTeamId} parameter.
     *
     * <p>Makes this team the owner of the new user's lifecycle, and the user an active member of it. Omit it to create a self-owned user. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists.  A team that owns a user's lifecycle decides when the account ends: deactivating the team deactivates the user and ends their memberships in every team. A self-owned user survives the teams they belong to.  The team must be active. With `team_id` as well, both name the same team, or the request answers `400`: a user is created into one team. The owner is set here only and no operation changes it afterwards.
     *
     * @param lifecycleOwnerTeamId Makes this team the owner of the new user's lifecycle, and the user an active member of it. Omit it to create a self-owned user. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists.  A team that owns a user's lifecycle decides when the account ends: deactivating the team deactivates the user and ends their memberships in every team. A self-owned user survives the teams they belong to.  The team must be active. With `team_id` as well, both name the same team, or the request answers `400`: a user is created into one team. The owner is set here only and no operation changes it afterwards.
     * @return this options instance for chaining
     */
    public CreatePlatformUserOptions lifecycleOwnerTeamId(String lifecycleOwnerTeamId) {
        this.lifecycleOwnerTeamId = lifecycleOwnerTeamId;
        return this;
    }

    /**
     * Returns the {@code lifecycleOwnerTeamId} parameter.
     *
     * <p>Makes this team the owner of the new user's lifecycle, and the user an active member of it. Omit it to create a self-owned user. Use the `id` that `createTeam` (`POST /teams`) returns or `queryTeams` (`POST /teams/query`) lists.  A team that owns a user's lifecycle decides when the account ends: deactivating the team deactivates the user and ends their memberships in every team. A self-owned user survives the teams they belong to.  The team must be active. With `team_id` as well, both name the same team, or the request answers `400`: a user is created into one team. The owner is set here only and no operation changes it afterwards.
     *
     * @return the {@code lifecycleOwnerTeamId} parameter, or {@code null} if unset
     */
    @Nullable
    public String lifecycleOwnerTeamId() {
        return lifecycleOwnerTeamId;
    }

    /**
     * Sets the end-to-end timeout for this call only, in milliseconds. It replaces the
     * transport's timeout for this call.
     *
     * @param timeout the timeout in milliseconds (positive), or {@code null} to keep the
     *     transport's timeout
     * @return this options instance for chaining
     * @throws IllegalArgumentException if {@code timeout} is not positive
     */
    public CreatePlatformUserOptions timeout(@Nullable Integer timeout) {
        if (timeout != null && timeout <= 0) {
            throw new IllegalArgumentException(
                    "Invalid timeout: must be a positive number of milliseconds (got " + timeout + ")");
        }
        this.timeout = timeout;
        return this;
    }

    /**
     * Returns the per-call timeout in milliseconds.
     *
     * @return the timeout, or {@code null} to use the transport's timeout
     */
    @Nullable
    public Integer timeout() {
        return timeout;
    }

    /**
     * Sets the retry count for this call only. It replaces the transport's retry count
     * for this call.
     *
     * @param maxRetries the number of retries ({@code 0} disables retries), or {@code null}
     *     to keep the transport's retry count
     * @return this options instance for chaining
     * @throws IllegalArgumentException if {@code maxRetries} is negative
     */
    public CreatePlatformUserOptions maxRetries(@Nullable Integer maxRetries) {
        if (maxRetries != null && maxRetries < 0) {
            throw new IllegalArgumentException(
                    "Invalid maxRetries: must be a non-negative integer (got " + maxRetries + ")");
        }
        this.maxRetries = maxRetries;
        return this;
    }

    /**
     * Returns the per-call retry count.
     *
     * @return the retry count, or {@code null} to use the transport's retry count
     */
    @Nullable
    public Integer maxRetries() {
        return maxRetries;
    }

    /**
     * Decides for this call only whether a failed attempt is sent again. It is asked before each
     * retry that is still possible, with the attempt that failed and whether the SDK would retry it
     * by its own rule, and its answer decides: {@code false} stops, {@code true} retries. It is not
     * asked when no retry is left, when the body can be sent only once, when the timeout leaves no
     * time for the wait, or after a timeout or a 401. What it throws ends the call.
     *
     * @param shouldRetry the decision, or {@code null} for the SDK's own rule
     * @return this options instance for chaining
     */
    public CreatePlatformUserOptions shouldRetry(
            @Nullable java.util.function.BiPredicate<com.zitadel.client.RetryInfo, Boolean> shouldRetry) {
        this.shouldRetry = shouldRetry;
        return this;
    }

    /**
     * Returns the retry decision of this call.
     *
     * @return the decision, or {@code null} for the SDK's own rule
     */
    @Nullable
    public java.util.function.BiPredicate<com.zitadel.client.RetryInfo, Boolean> shouldRetry() {
        return shouldRetry;
    }

    /**
     * Sets extra request headers for this call only. They are sent after the default
     * headers and replace a default header of the same name; the authentication headers
     * are applied after them.
     *
     * @param headers the headers to send, or {@code null} for none
     * @return this options instance for chaining
     */
    public CreatePlatformUserOptions headers(@Nullable Map<String, String> headers) {
        this.headers = headers == null ? null : java.util.Map.copyOf(headers);
        return this;
    }

    /**
     * Returns the per-call request headers.
     *
     * @return the headers, or {@code null} when none were set
     */
    @Nullable
    public Map<String, String> headers() {
        return headers;
    }

    /**
     * Query text appended after the encoded query parameters exactly as written, for a parameter
     * the specification does not declare. It may hold only URL query characters and complete
     * percent-encodings.
     *
     * @param rawQuery the query text to append, or {@code null} (or empty) to append nothing
     * @return this options instance for chaining
     * @throws IllegalArgumentException if {@code rawQuery} holds a character that is not allowed
     *     in a URL query or an incomplete percent-encoding
     */
    public CreatePlatformUserOptions rawQuery(@Nullable String rawQuery) {
        if (rawQuery != null && !isRawQuery(rawQuery)) {
            throw new IllegalArgumentException(
                    "Invalid raw query: must hold only URL query characters and complete percent-encodings");
        }
        this.rawQuery = rawQuery;
        return this;
    }

    /**
     * Returns the per-call raw query.
     *
     * @return the raw query, or {@code null} when none was set
     */
    @Nullable
    public String rawQuery() {
        return rawQuery;
    }

    /**
     * Fields for the request body that the specification does not declare. They are merged into
     * the top level of a JSON object body after the documented properties, in the order of the map,
     * and a key with the name of a documented property replaces its value. An operation with no
     * request body sends the map as its whole body. A value of {@code null} is sent as JSON
     * {@code null}. A call whose request body is not a JSON object (a form, multipart, binary,
     * array or scalar body) is refused before anything is sent.
     *
     * @param rawBody the fields to send, or {@code null} (or empty) to send none
     * @return this options instance for chaining
     */
    public CreatePlatformUserOptions rawBody(@Nullable Map<String, Object> rawBody) {
        this.rawBody =
                rawBody == null
                        ? null
                        : java.util.Collections.unmodifiableMap(new java.util.LinkedHashMap<>(rawBody));
        return this;
    }

    /**
     * Returns the per-call raw body fields.
     *
     * @return a copy of the fields in their order, or {@code null} when none were set
     */
    @Nullable
    public Map<String, Object> rawBody() {
        return rawBody == null ? null : new java.util.LinkedHashMap<>(rawBody);
    }

    /**
     * Leaves default headers out of this call: it is sent as if neither the configuration nor the
     * transport options held a header of these names, in any case. A header the call sets itself, and
     * the credential of the client, are still sent. A name that no default header has does nothing.
     *
     * @param omitHeaders the names of the headers, or {@code null} for none
     * @return this options instance for chaining
     */
    public CreatePlatformUserOptions omitHeaders(@Nullable List<String> omitHeaders) {
        this.omitHeaders = omitHeaders == null ? null : List.copyOf(omitHeaders);
        return this;
    }

    /**
     * Returns the names of the default headers this call leaves out.
     *
     * @return the names, or {@code null} when none were set
     */
    @Nullable
    public List<String> omitHeaders() {
        return omitHeaders;
    }

    /**
     * Sends this call to an absolute {@code http} or {@code https} URL that the server returned, such
     * as a saved link or a delta link, and still returns the typed result of the operation. The URL
     * takes the place of the base URL, the path and the documented query, so the path and query
     * arguments of the call are not sent. The credential of the client is sent only when the URL has
     * the origin (scheme, host and port) of the base URL. On a {@code Pages} method the URL is the
     * first page.
     *
     * @param requestUrl the URL, or {@code null} to call the documented one
     * @return this options instance for chaining
     * @throws IllegalArgumentException if {@code requestUrl} is not an absolute {@code http} or
     *     {@code https} URL
     */
    public CreatePlatformUserOptions requestUrl(@Nullable String requestUrl) {
        if (requestUrl != null && !isAbsoluteHttpUrl(requestUrl)) {
            throw new IllegalArgumentException("requestUrl must be an absolute http or https URL");
        }
        this.requestUrl = requestUrl;
        return this;
    }

    /**
     * Returns the URL this call is sent to in place of the documented one.
     *
     * @return the URL, or {@code null} when none was set
     */
    @Nullable
    public String requestUrl() {
        return requestUrl;
    }

    private static boolean isAbsoluteHttpUrl(String value) {
        if (!value.startsWith("http://") && !value.startsWith("https://")) {
            return false;
        }
        try {
            return java.net.URI.create(value).getHost() != null;
        } catch (IllegalArgumentException unparsable) {
            return false;
        }
    }

    /* RFC 3986 query characters: ASCII letters, digits, -._~, !$&'()*+,;=, :@/? and a percent
     * sign followed by exactly two hex digits. */
    private static boolean isRawQuery(String value) {
        int i = 0;
        while (i < value.length()) {
            char c = value.charAt(i);
            if (c == '%') {
                if (i + 2 >= value.length()
                        || !isHexDigit(value.charAt(i + 1))
                        || !isHexDigit(value.charAt(i + 2))) {
                    return false;
                }
                i += 3;
            } else if ((c >= 'a' && c <= 'z')
                    || (c >= 'A' && c <= 'Z')
                    || (c >= '0' && c <= '9')
                    || "-._~!$&'()*+,;=:@/?".indexOf(c) >= 0) {
                i++;
            } else {
                return false;
            }
        }
        return true;
    }

    private static boolean isHexDigit(char c) {
        return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F');
    }
}
