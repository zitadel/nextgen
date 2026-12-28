#nullable enable
namespace ZitadelClient.Api.Options;

/// <summary>
/// The response headers the success responses of the SubmitPlatformFlowStep operation declare, read in
/// their declared types.
/// </summary>
public sealed class SubmitPlatformFlowStep400ResponseHeaders
{
    private SubmitPlatformFlowStep400ResponseHeaders() { }

    /// <summary>The cookies this response sets, one `Set-Cookie` line per element; the
/// generated server emits the lines separately, since the comma-joined form
/// OpenAPI prescribes for array headers is invalid for `Set-Cookie`
/// (RFC 6265). Browsers never expose the header to script, so this shape
/// concerns server-side and generated non-browser clients only.
/// 
/// The first element is always the flow's cookie, `_zflow_{id}` for the
/// response's `id`, holding the encrypted flow state: HttpOnly, Secure,
/// SameSite=Strict, Path=/. Starting a flow and every submit response that
/// returns a step rotate it, including validation failures; a submission
/// refused with an error sets no cookie. `GET /flows/{flow_id}` sets it only
/// when the render resolved a parked SSO identity. A response whose `id`
/// differs from the request's deletes the cookie under the old one. Starting
/// a flow deletes the oldest flow cookies the request carried, so a browser
/// holds at most three. The `sso-redirect` response appends the
/// browser-binding cookie the callback checks.
/// </summary>
    public List<string>? SetCookie { get; private init; }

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
    public static SubmitPlatformFlowStep400ResponseHeaders From(ResponseHeaders headers)
    {
        ArgumentNullException.ThrowIfNull(headers);
        return new SubmitPlatformFlowStep400ResponseHeaders
        {
            SetCookie = headers.GetValues("Set-Cookie") is { Count: > 0 } header0 ? [.. header0] : null,
            CacheControl = ResponseHeaders.FirstOf(headers.GetValues("Cache-Control")) is string header1
                ? header1
                : null,
        };
    }
}
