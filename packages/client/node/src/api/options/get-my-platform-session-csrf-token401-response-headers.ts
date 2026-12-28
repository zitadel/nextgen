import type { ResponseHeaders } from '../../response-headers.js';

/**
 * The headers the success response of the getMyPlatformSessionCsrfToken operation declares,
 * read in their declared types. An absent header leaves its field undefined.
 */
export class GetMyPlatformSessionCsrfToken401ResponseHeaders {
  /**
   * Prevents browsers and shared caches from storing session-specific responses.
   * Example: private, no-store
   */
  readonly cacheControl: string | undefined;

  private constructor(headers: ResponseHeaders) {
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
  static from(headers: ResponseHeaders): GetMyPlatformSessionCsrfToken401ResponseHeaders {
    return new GetMyPlatformSessionCsrfToken401ResponseHeaders(headers);
  }
}

/** The value of the header with this name in any case, parsed, or undefined when it is absent. */
function readHeader<T>(headers: ResponseHeaders, wireName: string, parse: (value: string) => T): T | undefined {
  const value = headers.get(wireName);
  return value === undefined ? undefined : parse(value);
}
