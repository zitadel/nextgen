import { SerializationException } from '../../errors/serialization-exception.js';

import type { ResponseHeaders } from '../../response-headers.js';

/**
 * The headers the success response of the completePlatformUserPasskeyRegistration operation declares,
 * read in their declared types. An absent header leaves its field undefined.
 */
export class CompletePlatformUserPasskeyRegistration429ResponseHeaders {
  /** The `Retry-After` response header. */
  readonly retryAfter: number | undefined;

  private constructor(headers: ResponseHeaders) {
    this.retryAfter = readHeader(headers, 'Retry-After', (value) =>
      parseIntegerHeader('Retry-After', 'integer', value)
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
  static from(headers: ResponseHeaders): CompletePlatformUserPasskeyRegistration429ResponseHeaders {
    return new CompletePlatformUserPasskeyRegistration429ResponseHeaders(headers);
  }
}

/** The value of the header with this name in any case, parsed, or undefined when it is absent. */
function readHeader<T>(headers: ResponseHeaders, wireName: string, parse: (value: string) => T): T | undefined {
  const value = headers.get(wireName);
  return value === undefined ? undefined : parse(value);
}

/** The error for a header value that does not parse as its declared type. */
function invalidHeader(wireName: string, kind: string, value: string): SerializationException {
  return new SerializationException(`Response header '${wireName}' is not a valid ${kind}: '${value}'`);
}

/** A base-10 integer with an optional sign. */
function parseIntegerHeader(wireName: string, kind: string, value: string): number {
  if (!/^[+-]?\d+$/.test(value)) {
    throw invalidHeader(wireName, kind, value);
  }
  const number = Number(value);
  /* A plain integer is 32 bits wide in every SDK; a long is 64 bits. */
  if (kind === 'integer' && (number < -2147483648 || number > 2147483647)) {
    throw invalidHeader(wireName, kind, value);
  }
  return number;
}
