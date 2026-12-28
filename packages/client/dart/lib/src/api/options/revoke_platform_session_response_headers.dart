import '../../api_http_response.dart';
import '../../errors/serialization_exception.dart';

/// The headers the success response of the revokePlatformSession operation declares,
/// read in their declared types from the raw response headers that a
/// `...WithHttpInfo` call returns in `ApiResult.headers`.
class RevokePlatformSessionResponseHeaders {
  /// Present only when the cookie revoked its own session: the session cookie, cleared (`Max-Age=0`). 
  ///
  /// Example: `__Host-zitadel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax`
  final List<String>? setCookie;

  /// Creates the headers from values already parsed.
  const RevokePlatformSessionResponseHeaders({
    this.setCookie,
  });

  /// Reads each declared header from [headers] by name, in any case. An absent
  /// header leaves its field null; a value that does not parse as the declared
  /// type raises [SerializationException]. A `Set-Cookie` field is the list of
  /// every line the response carried, never a joined string.
  factory RevokePlatformSessionResponseHeaders.from(ResponseHeaders headers) => RevokePlatformSessionResponseHeaders(
        setCookie: _lines(headers, 'Set-Cookie'),
      );

  /// Every line of the header [name], or null when the response did not carry
  /// it.
  static List<String>? _lines(ResponseHeaders headers, String name) {
    final values = headers.values(name);
    return values.isEmpty ? null : values;
  }
}
