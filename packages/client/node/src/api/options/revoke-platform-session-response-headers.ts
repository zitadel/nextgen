import type { ResponseHeaders } from '../../response-headers.js';

/**
 * The headers the success response of the revokePlatformSession operation declares,
 * read in their declared types. An absent header leaves its field undefined.
 */
export class RevokePlatformSessionResponseHeaders {
  /**
   * Present only when the cookie revoked its own session: the session cookie, cleared (`Max-Age=0`).
   * Example: __Host-zitadel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax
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
  static from(headers: ResponseHeaders): RevokePlatformSessionResponseHeaders {
    return new RevokePlatformSessionResponseHeaders(headers);
  }
}

/** The value of the header with this name in any case, parsed, or undefined when it is absent. */
function readHeader<T>(headers: ResponseHeaders, wireName: string, parse: (value: string) => T): T | undefined {
  const value = headers.get(wireName);
  return value === undefined ? undefined : parse(value);
}
