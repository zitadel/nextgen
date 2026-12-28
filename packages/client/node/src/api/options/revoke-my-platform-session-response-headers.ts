import type { ResponseHeaders } from '../../response-headers.js';

/**
 * The headers the success response of the revokeMyPlatformSession operation declares,
 * read in their declared types. An absent header leaves its field undefined.
 */
export class RevokeMyPlatformSessionResponseHeaders {
  /**
   * The session cookie holding the token of the latest session:
 * `__Host-zitadel_session` with `Secure`, or `zitadel_session` without it over
 * plain http to a loopback host.
 * The server rotates it on every session exchange, and clients use it to authenticate API requests.
 * The server clears it when the session is revoked (sign-out).
   * Example: __Host-zitadel_session=<session-token>; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=<ttl-seconds>
   */
  readonly setCookie: string | undefined;

  private constructor(headers: ResponseHeaders) {
    this.setCookie = readHeader(headers, 'Set-Cookie', (value) =>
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
  static from(headers: ResponseHeaders): RevokeMyPlatformSessionResponseHeaders {
    return new RevokeMyPlatformSessionResponseHeaders(headers);
  }
}

/** The value of the header with this name in any case, parsed, or undefined when it is absent. */
function readHeader<T>(headers: ResponseHeaders, wireName: string, parse: (value: string) => T): T | undefined {
  const value = headers.get(wireName);
  return value === undefined ? undefined : parse(value);
}
