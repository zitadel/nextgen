#nullable enable
namespace ZitadelClient.Api.Options;

/// <summary>
/// The response headers the success responses of the GetMyPlatformSessionCsrfToken operation declare, read in
/// their declared types.
/// </summary>
public sealed class GetMyPlatformSessionCsrfToken401ResponseHeaders
{
    private GetMyPlatformSessionCsrfToken401ResponseHeaders() { }

    /// <summary>Prevents browsers and shared caches from storing session-specific responses.</summary>
    /// <example>Example: private, no-store</example>
    public string? CacheControl { get; private init; }

    /// <summary>
    /// Reads the declared headers from the raw response headers, such as
    /// <see cref="ApiResult{T}.Headers"/>. A header name is matched whatever its case, and a
    /// header the response does not carry stays null. A declared Set-Cookie header is the list of
    /// its lines, and every other header is its joined value.
    /// </summary>
    /// <param name="headers">The response headers.</param>
    /// <returns>The declared headers in their declared types.</returns>
    /// <exception cref="ZitadelClient.Errors.SerializationException">A header value does not parse as its declared type.</exception>
    public static GetMyPlatformSessionCsrfToken401ResponseHeaders From(ResponseHeaders headers)
    {
        ArgumentNullException.ThrowIfNull(headers);
        return new GetMyPlatformSessionCsrfToken401ResponseHeaders
        {
            CacheControl = ResponseHeaders.FirstOf(headers.GetValues("Cache-Control")) is string header0
                ? header0
                : null,
        };
    }
}
