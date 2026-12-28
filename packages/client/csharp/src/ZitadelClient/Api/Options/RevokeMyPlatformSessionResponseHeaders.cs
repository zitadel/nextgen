#nullable enable
namespace ZitadelClient.Api.Options;

/// <summary>
/// The response headers the success responses of the RevokeMyPlatformSession operation declare, read in
/// their declared types.
/// </summary>
public sealed class RevokeMyPlatformSessionResponseHeaders
{
    private RevokeMyPlatformSessionResponseHeaders() { }

    /// <summary>The session cookie holding the token of the latest session:
/// `__Host-zitadel_session` with `Secure`, or `zitadel_session` without it over
/// plain http to a loopback host.
/// The server rotates it on every session exchange, and clients use it to authenticate API requests.
/// The server clears it when the session is revoked (sign-out).
/// </summary>
    /// <example><![CDATA[Example: __Host-zitadel_session=<session-token>; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=<ttl-seconds>]]></example>
    public List<string>? SetCookie { get; private init; }

    /// <summary>
    /// Reads the declared headers from the raw response headers, such as
    /// <see cref="ApiResult{T}.Headers"/>. A header name is matched whatever its case, and a
    /// header the response does not carry stays null. A declared Set-Cookie header is the list of
    /// its lines, and every other header is its joined value.
    /// </summary>
    /// <param name="headers">The response headers.</param>
    /// <returns>The declared headers in their declared types.</returns>
    /// <exception cref="ZitadelClient.Errors.SerializationException">A header value does not parse as its declared type.</exception>
    public static RevokeMyPlatformSessionResponseHeaders From(ResponseHeaders headers)
    {
        ArgumentNullException.ThrowIfNull(headers);
        return new RevokeMyPlatformSessionResponseHeaders
        {
            SetCookie = headers.GetValues("Set-Cookie") is { Count: > 0 } header0 ? [.. header0] : null,
        };
    }
}
