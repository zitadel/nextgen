#nullable enable
namespace ZitadelClient.Api.Options;

/// <summary>
/// The response headers the success responses of the RevokePlatformSession operation declare, read in
/// their declared types.
/// </summary>
public sealed class RevokePlatformSessionResponseHeaders
{
    private RevokePlatformSessionResponseHeaders() { }

    /// <summary>Present only when the cookie revoked its own session: the session cookie, cleared (`Max-Age=0`). </summary>
    /// <example>Example: __Host-zitadel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax</example>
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
    public static RevokePlatformSessionResponseHeaders From(ResponseHeaders headers)
    {
        ArgumentNullException.ThrowIfNull(headers);
        return new RevokePlatformSessionResponseHeaders
        {
            SetCookie = headers.GetValues("Set-Cookie") is { Count: > 0 } header0 ? [.. header0] : null,
        };
    }
}
