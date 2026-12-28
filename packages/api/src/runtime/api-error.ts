/**
 * Framework-neutral failure type the orval-generated client throws on
 * any non-2xx response. Carries the HTTP status, the parsed error body
 * (the spec's `{code, message, details?}` envelope when the server
 * returned one), and the request URL — enough for callers to map to
 * their own error taxonomy without re-implementing the fetch layer.
 *
 * Callers that don't care about the distinction can catch `ApiError`
 * generically; callers that do (the CLI's `toZitadelError`) read
 * `status` and decide.
 */
export class ApiError extends Error {
  readonly status: number;
  readonly url: string;
  readonly body: unknown;
  /**
   * The server's ID for the request, from its `X-Request-Id` header: the
   * reference that finds the request in the server's logs, to show beside the
   * error. `undefined` when the response carried none, as from a proxy.
   */
  readonly requestId: string | undefined;
  /** The `code` of the server's error envelope, `undefined` when the body has none. */
  readonly code: string | undefined;

  constructor(status: number, url: string, body: unknown, message: string, requestId?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.url = url;
    this.body = body;
    this.requestId = requestId;
    const code = (body as { code?: unknown } | null | undefined)?.code;
    this.code = typeof code === "string" ? code : undefined;
  }
}

/**
 * The constructor every {@link ApiError} subclass shares, so a class can be
 * picked by status and built with the same arguments.
 */
export type ApiErrorConstructor = new (
  status: number,
  url: string,
  body: unknown,
  message: string,
  requestId?: string,
) => ApiError;

/**
 * A response with a `4xx` status: the request was refused as sent. Catch it to
 * handle every client-side refusal at once; catch a status class such as
 * {@link HttpNotFoundError} to handle one.
 */
export class HttpClientError extends ApiError {
  override readonly name: string = "HttpClientError";
}

/**
 * A response with a `5xx` status: the server failed to fulfil a request it
 * accepted. Catch it to handle every server-side failure at once; catch a status
 * class such as {@link HttpServiceUnavailableError} to handle one.
 */
export class HttpServerError extends ApiError {
  override readonly name: string = "HttpServerError";
}

/**
 * A `400` response: the request is malformed or invalid as sent.
 */
export class HttpBadRequestError extends HttpClientError {
  static readonly status = 400 as const;
  override readonly name: string = "HttpBadRequestError";
}

/**
 * A `401` response: the request has no valid credential to act with.
 */
export class HttpUnauthorizedError extends HttpClientError {
  static readonly status = 401 as const;
  override readonly name: string = "HttpUnauthorizedError";
}

/**
 * A `403` response: the credential is valid but not allowed to do this.
 */
export class HttpForbiddenError extends HttpClientError {
  static readonly status = 403 as const;
  override readonly name: string = "HttpForbiddenError";
}

/**
 * A `404` response: the server has no resource or operation at the path.
 */
export class HttpNotFoundError extends HttpClientError {
  static readonly status = 404 as const;
  override readonly name: string = "HttpNotFoundError";
}

/**
 * A `405` response: the path exists but does not take this method.
 */
export class HttpMethodNotAllowedError extends HttpClientError {
  static readonly status = 405 as const;
  override readonly name: string = "HttpMethodNotAllowedError";
}

/**
 * A `409` response: the request conflicts with the current state of the resource.
 */
export class HttpConflictError extends HttpClientError {
  static readonly status = 409 as const;
  override readonly name: string = "HttpConflictError";
}

/**
 * A `410` response: the resource existed and was removed for good.
 */
export class HttpGoneError extends HttpClientError {
  static readonly status = 410 as const;
  override readonly name: string = "HttpGoneError";
}

/**
 * A `413` response: the body of the request is longer than the server takes.
 */
export class HttpRequestEntityTooLargeError extends HttpClientError {
  static readonly status = 413 as const;
  override readonly name: string = "HttpRequestEntityTooLargeError";
}

/**
 * A `421` response: the request reached a server that does not serve it, such
 * as a cell asked about another cell's project. The error names the server
 * that does.
 */
export class HttpMisdirectedRequestError extends HttpClientError {
  static readonly status = 421 as const;
  override readonly name: string = "HttpMisdirectedRequestError";
}

/**
 * A `422` response: the request is well formed but its content is rejected.
 */
export class HttpUnprocessableEntityError extends HttpClientError {
  static readonly status = 422 as const;
  override readonly name: string = "HttpUnprocessableEntityError";
}

/**
 * A `429` response: the caller sent too many requests and must slow down.
 */
export class HttpTooManyRequestsError extends HttpClientError {
  static readonly status = 429 as const;
  override readonly name: string = "HttpTooManyRequestsError";
}

/**
 * A `500` response: the server failed for a reason it did not expect.
 */
export class HttpInternalServerError extends HttpServerError {
  static readonly status = 500 as const;
  override readonly name: string = "HttpInternalServerError";
}

/**
 * A `501` response: the server does not support what the request asks for.
 */
export class HttpNotImplementedError extends HttpServerError {
  static readonly status = 501 as const;
  override readonly name: string = "HttpNotImplementedError";
}

/**
 * A `503` response: the server is unavailable now, and may be later.
 */
export class HttpServiceUnavailableError extends HttpServerError {
  static readonly status = 503 as const;
  override readonly name: string = "HttpServiceUnavailableError";
}

/**
 * The class of one error code: the class of its status, narrowed to that code.
 * It has a static `status` only when its parent does, so a code answered with
 * more than one status has none.
 */
export type ApiErrorCodeClass<
  E extends ApiError,
  C extends string,
  P extends ApiErrorConstructor = ApiErrorConstructor & { readonly status: number },
> = (new (
  status: number,
  url: string,
  body: unknown,
  message: string,
  requestId?: string,
) => E & { readonly code: C }) &
  (P extends { readonly status: infer S } ? { readonly status: S } : unknown);

/**
 * The class name of an error code: its words, capitalised, then `Error`, so
 * `proj.not_found` is `ProjNotFoundError`.
 *
 * @param code - An error code of the spec.
 * @returns The class name.
 */
export function errorClassName(code: string): string {
  return `${code
    .split(/[._-]/)
    .map((word) => word.charAt(0).toUpperCase() + word.slice(1))
    .join("")}Error`;
}

/**
 * Makes the class of one error code. It matches by status class and `code`, so
 * `customFetch` throws only the status classes and never references a code
 * class: a bundle holds just the ones an app imports. An error built from the
 * class itself carries the class's code, whatever its body says.
 *
 * @param Status - The class of the status the code is answered with.
 * @param code - The error code.
 * @returns A subclass of `Status` that `instanceof` matches against any
 * instance of `Status` carrying the code. A subclass of it matches only its own
 * instances.
 */
export function errorCodeClass<P extends ApiErrorConstructor, C extends string>(
  Status: P,
  code: C,
): ApiErrorCodeClass<InstanceType<P>, C, P> {
  class ErrorCodeClass extends (Status as ApiErrorConstructor) {
    override readonly code: string = code;

    static override [Symbol.hasInstance](value: unknown): boolean {
      // biome-ignore lint/complexity/noThisInStatic: `this` is the subclass being tested.
      if (this !== ErrorCodeClass) {
        // biome-ignore lint/complexity/noThisInStatic: `this` is the subclass being tested.
        return Function.prototype[Symbol.hasInstance].call(this, value);
      }
      return value instanceof Status && (value as ApiError).code === code;
    }
  }
  Object.defineProperty(ErrorCodeClass, "name", { value: errorClassName(code) });
  return ErrorCodeClass as unknown as ApiErrorCodeClass<InstanceType<P>, C, P>;
}

/**
 * The status class for each status the client has one for. A status absent
 * here is answered with {@link HttpClientError} or {@link HttpServerError}, by
 * its class.
 */
export const statusErrors: Readonly<Partial<Record<number, ApiErrorConstructor>>> = {
  400: HttpBadRequestError,
  401: HttpUnauthorizedError,
  403: HttpForbiddenError,
  404: HttpNotFoundError,
  405: HttpMethodNotAllowedError,
  409: HttpConflictError,
  410: HttpGoneError,
  413: HttpRequestEntityTooLargeError,
  421: HttpMisdirectedRequestError,
  422: HttpUnprocessableEntityError,
  429: HttpTooManyRequestsError,
  500: HttpInternalServerError,
  501: HttpNotImplementedError,
  503: HttpServiceUnavailableError,
};
