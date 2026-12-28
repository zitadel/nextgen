import type { ResponseHeaders } from '../../response-headers.js';

/**
 * The headers the success response of the submitPlatformFlowStep operation declares,
 * read in their declared types. An absent header leaves its field undefined.
 */
export class SubmitPlatformFlowStep400ResponseHeaders {
  /** The cookies this response sets, one `Set-Cookie` line per element; the
 * generated server emits the lines separately, since the comma-joined form
 * OpenAPI prescribes for array headers is invalid for `Set-Cookie`
 * (RFC 6265). Browsers never expose the header to script, so this shape
 * concerns server-side and generated non-browser clients only.
 *
 * The first element is always the flow's cookie, `_zflow_{id}` for the
 * response's `id`, holding the encrypted flow state: HttpOnly, Secure,
 * SameSite=Strict, Path=/. Starting a flow and every submit response that
 * returns a step rotate it, including validation failures; a submission
 * refused with an error sets no cookie. `GET /flows/{flow_id}` sets it only
 * when the render resolved a parked SSO identity. A response whose `id`
 * differs from the request's deletes the cookie under the old one. Starting
 * a flow deletes the oldest flow cookies the request carried, so a browser
 * holds at most three. The `sso-redirect` response appends the
 * browser-binding cookie the callback checks. */
  readonly setCookie: Array<string> | undefined;
  /**
   * Prevents browsers and shared caches from storing session-specific responses.
   * Example: private, no-store
   */
  readonly cacheControl: string | undefined;

  private constructor(headers: ResponseHeaders) {
    {
      /* Each Set-Cookie line is one item: a cookie's Expires holds a comma, so a line is never split. */
      const lines = headers.getAll('Set-Cookie');
      this.setCookie = lines.length === 0
        ? undefined
        : lines.map((value) => value);
    }
    this.cacheControl = readHeader(headers, 'Cache-Control', (value) =>
      value
    );
  }

  /**
   * Reads the declared headers from a response's headers, matching each name
   * without regard to case. A declared list takes every line and splits
   * each on its commas; any other header is read as its single value.
   *
   * @param headers the response headers, for example `ApiResult.headers`
   * @returns the headers in their declared types
   * @throws SerializationException when a header value does not parse as its declared type
   */
  static from(headers: ResponseHeaders): SubmitPlatformFlowStep400ResponseHeaders {
    return new SubmitPlatformFlowStep400ResponseHeaders(headers);
  }
}

/** The value of the header with this name in any case, parsed, or undefined when it is absent. */
function readHeader<T>(headers: ResponseHeaders, wireName: string, parse: (value: string) => T): T | undefined {
  const value = headers.get(wireName);
  return value === undefined ? undefined : parse(value);
}
