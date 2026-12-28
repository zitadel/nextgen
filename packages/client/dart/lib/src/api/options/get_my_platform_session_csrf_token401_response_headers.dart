import '../../api_http_response.dart';
import '../../errors/serialization_exception.dart';

/// The headers the success response of the getMyPlatformSessionCsrfToken operation declares,
/// read in their declared types from the raw response headers that a
/// `...WithHttpInfo` call returns in `ApiResult.headers`.
class GetMyPlatformSessionCsrfToken401ResponseHeaders {
  /// Prevents browsers and shared caches from storing session-specific responses.
  ///
  /// Example: `private, no-store`
  final String? cacheControl;

  /// Creates the headers from values already parsed.
  const GetMyPlatformSessionCsrfToken401ResponseHeaders({
    this.cacheControl,
  });

  /// Reads each declared header from [headers] by name, in any case. An absent
  /// header leaves its field null; a value that does not parse as the declared
  /// type raises [SerializationException]. A `Set-Cookie` field is the list of
  /// every line the response carried, never a joined string.
  factory GetMyPlatformSessionCsrfToken401ResponseHeaders.from(ResponseHeaders headers) => GetMyPlatformSessionCsrfToken401ResponseHeaders(
        cacheControl: _read(headers, 'Cache-Control', (value) => value),
      );

  /// The value of the header [name] in [headers] (see [ResponseHeaders.get]),
  /// run through [parse]; null when the header is absent.
  static T? _read<T>(
    ResponseHeaders headers,
    String name,
    T Function(String value) parse,
  ) {
    final value = headers.value(name);
    return value == null ? null : parse(value);
  }
}
