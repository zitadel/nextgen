import '../../api_http_response.dart';
import '../../errors/serialization_exception.dart';

/// The headers the success response of the exchangePlatformHandoff operation declares,
/// read in their declared types from the raw response headers that a
/// `...WithHttpInfo` call returns in `ApiResult.headers`.
class ExchangePlatformHandoffResponseHeaders {
  /// The session cookie holding the token of the latest session:
/// `__Host-zitadel_session` with `Secure`, or `zitadel_session` without it over
/// plain http to a loopback host.
/// The server rotates it on every session exchange, and clients use it to authenticate API requests.
/// The server clears it when the session is revoked (sign-out).
/// 
  ///
  /// Example: `__Host-zitadel_session=<session-token>; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=<ttl-seconds>`
  final List<String>? setCookie;

  /// Creates the headers from values already parsed.
  const ExchangePlatformHandoffResponseHeaders({
    this.setCookie,
  });

  /// Reads each declared header from [headers] by name, in any case. An absent
  /// header leaves its field null; a value that does not parse as the declared
  /// type raises [SerializationException]. A `Set-Cookie` field is the list of
  /// every line the response carried, never a joined string.
  factory ExchangePlatformHandoffResponseHeaders.from(ResponseHeaders headers) => ExchangePlatformHandoffResponseHeaders(
        setCookie: _lines(headers, 'Set-Cookie'),
      );

  /// Every line of the header [name], or null when the response did not carry
  /// it.
  static List<String>? _lines(ResponseHeaders headers, String name) {
    final values = headers.values(name);
    return values.isEmpty ? null : values;
  }
}
