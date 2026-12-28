#nullable enable
namespace ZitadelClient.Api.Options;

/// <summary>
/// The response headers the success responses of the CompletePlatformUserPasskeyRegistration operation declare, read in
/// their declared types.
/// </summary>
public sealed class CompletePlatformUserPasskeyRegistration429ResponseHeaders
{
    private CompletePlatformUserPasskeyRegistration429ResponseHeaders() { }

    /// <summary>The Retry-After response header, or null when the response does not carry it.</summary>
    public int? RetryAfter { get; private init; }

    /// <summary>
    /// Reads the declared headers from the raw response headers, such as
    /// <see cref="ApiResult{T}.Headers"/>. A header name is matched whatever its case, and a
    /// header the response does not carry stays null. A declared Set-Cookie header is the list of
    /// its lines, and every other header is its joined value.
    /// </summary>
    /// <param name="headers">The response headers.</param>
    /// <returns>The declared headers in their declared types.</returns>
    /// <exception cref="ZitadelClient.Errors.SerializationException">A header value does not parse as its declared type.</exception>
    public static CompletePlatformUserPasskeyRegistration429ResponseHeaders From(ResponseHeaders headers)
    {
        ArgumentNullException.ThrowIfNull(headers);
        return new CompletePlatformUserPasskeyRegistration429ResponseHeaders
        {
            RetryAfter = ResponseHeaders.FirstOf(headers.GetValues("Retry-After")) is string header0
                ? int.TryParse(header0, System.Globalization.NumberStyles.AllowLeadingSign, System.Globalization.CultureInfo.InvariantCulture, out int header0Value) ? header0Value : throw Invalid("Retry-After", "integer", header0)
                : null,
        };
    }

    /// <summary>The error raised for a header value that does not parse as its declared type.</summary>
    private static ZitadelClient.Errors.SerializationException Invalid(string name, string kind, string value)
    {
        return new ZitadelClient.Errors.SerializationException(
            "Response header '" + name + "' is not a valid " + kind + ": '" + value + "'"
        );
    }
}
