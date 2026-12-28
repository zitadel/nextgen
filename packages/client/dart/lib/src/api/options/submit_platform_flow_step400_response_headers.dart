import '../../api_http_response.dart';
import '../../errors/serialization_exception.dart';

/// The headers the success response of the submitPlatformFlowStep operation declares,
/// read in their declared types from the raw response headers that a
/// `...WithHttpInfo` call returns in `ApiResult.headers`.
class SubmitPlatformFlowStep400ResponseHeaders {
  /// The cookies this response sets, one `Set-Cookie` line per element; the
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
/// 
  final List<String>? setCookie;

  /// Prevents browsers and shared caches from storing session-specific responses.
  ///
  /// Example: `private, no-store`
  final String? cacheControl;

  /// Creates the headers from values already parsed.
  const SubmitPlatformFlowStep400ResponseHeaders({
    this.setCookie,
    this.cacheControl,
  });

  /// Reads each declared header from [headers] by name, in any case. An absent
  /// header leaves its field null; a value that does not parse as the declared
  /// type raises [SerializationException]. A `Set-Cookie` field is the list of
  /// every line the response carried, never a joined string.
  factory SubmitPlatformFlowStep400ResponseHeaders.from(ResponseHeaders headers) => SubmitPlatformFlowStep400ResponseHeaders(
        setCookie: _lines(headers, 'Set-Cookie'),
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

  /// Every line of the header [name], or null when the response did not carry
  /// it.
  static List<String>? _lines(ResponseHeaders headers, String name) {
    final values = headers.values(name);
    return values.isEmpty ? null : values;
  }
}
