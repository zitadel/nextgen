import {
  createZitadelApi,
  type ZitadelApi,
  ZitadelClient as Client,
  type ZitadelClientSettings,
} from "@zitadel/api/client";
import { ProjOriginNotAllowedError } from "@zitadel/api/generated/errors";
import { operations } from "@zitadel/api/generated/operations";
import {
  ApiError,
  apiErrorMessage,
  createApiError,
  HttpConflictError,
  HttpForbiddenError,
  HttpGoneError,
  HttpNotFoundError,
  HttpServerError,
  HttpTooManyRequestsError,
  HttpUnauthorizedError,
  NetworkError,
} from "@zitadel/api/runtime/fetch";

import {
  BackendError,
  ConflictError,
  ForbiddenError,
  InvalidError,
  NotFoundError,
  UnauthorizedError,
  UnavailableError,
} from "./errors";

/**
 * How long one platform request may take, response body included, before it
 * fails as unavailable. Without it a server that accepts the connection and
 * never answers holds the command for the runtime's own limit — minutes.
 */
export const REQUEST_TIMEOUT_MS = 30_000;

/**
 * The backend error the status of a refused response becomes.
 *
 * @param error - The failure the transport raised for a non-2xx response.
 * @returns The matching {@link BackendError}.
 */
function refusalOf(error: ApiError): BackendError {
  const options = {
    status: error.status,
    url: error.url,
    body: error.body,
    requestId: error.requestId,
    cause: error,
  };
  const message = apiErrorMessage(error);
  // A 410 is gone rather than never there — the claim window that closed, the
  // flow that already completed — but either way what was asked for is not
  // there, and neither is a request to correct and send again.
  if (error instanceof HttpNotFoundError || error instanceof HttpGoneError) {
    return new NotFoundError(message, options);
  }
  if (error instanceof HttpConflictError) {
    return new ConflictError(message, options);
  }
  if (error instanceof HttpUnauthorizedError) {
    return new UnauthorizedError(message, options);
  }
  if (error instanceof HttpForbiddenError && !(error instanceof ProjOriginNotAllowedError)) {
    return new ForbiddenError(message, options);
  }
  // Too many requests: the server is telling the caller to come back, not that
  // the request was wrong, so it joins the failures a caller may retry rather
  // than the ones it must fix.
  if (error instanceof HttpTooManyRequestsError || error instanceof HttpServerError) {
    return new UnavailableError(message, options);
  }
  return new InvalidError(message, options);
}

/**
 * The backend error a transport failure becomes. A response the server refused
 * is classified by its status; a request that got no response is unavailable.
 * Anything else is returned as it came.
 *
 * @param error - The failure the transport raised.
 * @returns The matching {@link BackendError}, or `error` when it is neither.
 */
export function translateFailure(error: unknown): unknown {
  if (error instanceof NetworkError) {
    return new UnavailableError(error.message, {
      url: error.url,
      why: error.reason,
      cause: error,
    });
  }
  if (error instanceof ApiError) {
    return refusalOf(error);
  }
  return error;
}

/**
 * The failure of a response the server refused, for a caller that sends its own
 * requests and so meets the status itself.
 *
 * @param status - The HTTP status.
 * @param url - The URL that was requested.
 * @param body - The parsed body the server answered with.
 * @param message - What to say when the body holds no message of its own.
 * @returns The matching {@link BackendError}.
 */
export function responseFailure(
  status: number,
  url: string,
  body: unknown,
  message: string,
): BackendError {
  return refusalOf(createApiError(status, url, body, message));
}

/** The typed Zitadel client: every operation of the API. */
export type ZitadelClient = ZitadelApi;

/**
 * What the CLI makes a client from: the run's signal is required, the rest
 * optional. No `fetch` and no `onRequest`: `OperationService` sends its own
 * requests from the connection, so neither would see every request.
 */
export type ZitadelClientOptions = Omit<ZitadelClientSettings, "fetch" | "onRequest" | "signal"> & {
  signal: AbortSignal;
};

/**
 * Build the typed Zitadel client the CLI talks to the server through.
 *
 * Responses are answered exactly as the server sent them, so a caller that
 * stores, compares or sends back what it reads — `project create` writes the server's
 * canonical body to the project's files, `deploy` diffs against them, the
 * resource lists send each page's cursor back — holds the bytes the server
 * meant. Escaping the text that could drive a terminal belongs to whatever
 * prints it, and `BaseCommand.emit` does it for every command at once.
 *
 * Every failure is raised as a {@link BackendError}. Every request is bounded by
 * {@link REQUEST_TIMEOUT_MS}, unless the caller sets its own `timeoutMs`, and is
 * cancelled when the `signal` the caller passes aborts. A command passes its
 * own, so Ctrl-C stops what it has in flight.
 *
 * The timeout is settled once, so the client and the connection a service
 * reads cannot disagree: spreading `opts` over a default would let an explicit
 * `undefined` wipe it, leaving the client unbounded while the connection said
 * 30s.
 *
 * @param opts - Where to point the client, what to authenticate with, and the run's signal.
 * @returns The client.
 */
export function createZitadelClient(opts: ZitadelClientOptions): ZitadelClient {
  refuseInsecureTransport(opts.baseUrl, opts.token);
  return createZitadelApi(
    new Client({ ...opts, timeoutMs: opts.timeoutMs ?? REQUEST_TIMEOUT_MS }),
    {
      onError: (error: unknown): never => {
        throw translateFailure(error);
      },
    },
  );
}

/**
 * The variable that lets a credential travel over plain HTTP to a server that
 * is not on this machine, for a network the person trusts: a container
 * network, a VPN.
 */
const ALLOW_INSECURE_HTTP = "ZITADEL_ALLOW_INSECURE_HTTP";

/**
 * Whether `host` names this machine: `localhost`, a name under `.localhost`,
 * `127.0.0.0/8` or `::1`. The rule `isLoopbackHost` in `lib/host` states, kept
 * here because the backend reaches nothing under `lib/` outside itself.
 *
 * @param host - A URL's `hostname`.
 * @returns Whether a connection to it stays on the computer.
 */
function onThisMachine(host: string): boolean {
  return (
    host === "localhost" ||
    host.endsWith(".localhost") ||
    host === "[::1]" ||
    /^127(\.\d{1,3}){3}$/.test(host)
  );
}

/**
 * Refuses to send a credential over plain HTTP to a server that is not on
 * this machine, where anyone on the network between could read it and act
 * with it. A loopback address never leaves the computer, so a local server
 * keeps working over HTTP; a request with no credential sends nothing to
 * read; `ZITADEL_ALLOW_INSECURE_HTTP=1` lets it through on a network the
 * person trusts. The variable is read from the process environment alone,
 * as `ZITADEL_TOKEN` is, never from a project's `.env` files: a file in the
 * folder can name any server, and must not be able to downgrade how a
 * credential travels to it too.
 *
 * @param baseUrl - The server the client is pointed at.
 * @param token - The credential the client sends, if any.
 * @throws {BackendError} `backend-insecure-transport` when the credential would leave the machine unencrypted.
 */
function refuseInsecureTransport(baseUrl: string | undefined, token: unknown): void {
  if (token === undefined || token === "" || baseUrl === undefined || !URL.canParse(baseUrl)) {
    return;
  }
  const url = new URL(baseUrl);
  if (
    url.protocol !== "http:" ||
    onThisMachine(url.hostname) ||
    process.env[ALLOW_INSECURE_HTTP] === "1"
  ) {
    return;
  }
  throw new BackendError(`A credential is not sent to ${url.origin} over plain HTTP`, {
    refused: "backend-insecure-transport",
    details: { server: url.origin },
  });
}

/** Where a client was pointed. */
export type Connection = Readonly<{
  baseUrl: string;
  token: string | undefined;
  signal: AbortSignal;
  timeoutMs: number;
  userAgent: string | undefined;
}>;

/**
 * Where a client was pointed. For a service that sends a request the generated
 * client has no function for, and so must send it the way the client does.
 *
 * @param client - A client `createZitadelClient` made.
 * @returns The server, the credential, the signal and the deadline.
 */
/** A client function's name: the operation id with a lower-case first letter. */
function functionName(operationId: string): string {
  return operationId.charAt(0).toLowerCase() + operationId.slice(1);
}

/** What a paged function carries besides fetching one page. */
const PAGED = ["pages", "items", "all"] as const;

/**
 * The same client acting on the platform: every project operation the
 * platform has as its own runs that one (`queryUsers` runs
 * `queryPlatformUsers`, on `/platform/users/query`), with the project argument
 * every project operation takes first dropped. A service built for a
 * project's users, teams or sessions then reads the platform's, and names no
 * project: the platform is no project a request can name. A project operation
 * the platform has no operation of its own for fails before anything is sent.
 *
 * @param client - The client a run opened.
 * @returns The client on the platform.
 */
export function onThePlatform(client: ZitadelClient): ZitadelClient {
  // An empty target: the client may be frozen, and a proxy must answer a
  // frozen property with its own value.
  return new Proxy({} as ZitadelClient, {
    get(_target, property) {
      const name = typeof property === "string" ? property : undefined;
      if (name === undefined || !PROJECT_OPERATIONS.has(name)) {
        return Reflect.get(client, property);
      }
      const own = PLATFORM_OPERATIONS.get(name);
      const call: unknown = own === undefined ? undefined : Reflect.get(client, own);
      if (typeof call !== "function") {
        return () => {
          return Promise.reject(
            new InvalidError(`${name} acts on a project, and the platform has no operation for it`),
          );
        };
      }
      return platformCall(call as Callable);
    },
  });
}

/** A client function, with the paging it may carry. */
type Callable = ((...args: unknown[]) => unknown) &
  Partial<Record<(typeof PAGED)[number], (...args: unknown[]) => unknown>>;

/**
 * The platform's own operation, called as the project operation it stands
 * for: the project argument first, which it drops.
 */
function platformCall(own: Callable): Callable {
  const run: Callable = (_project: unknown, ...rest: unknown[]) => {
    return own(...rest);
  };
  for (const verb of PAGED) {
    const paged = own[verb];
    if (paged !== undefined) {
      run[verb] = (_project: unknown, ...rest: unknown[]) => {
        return paged(...rest);
      };
    }
  }
  return run;
}

/** The client functions of the operations on a project's path. */
const PROJECT_OPERATIONS: ReadonlySet<string> = new Set(
  operations
    .filter(({ path }) => {
      return path.startsWith("/projects/{project_id}");
    })
    .map(({ id }) => {
      return functionName(id);
    }),
);

/** The platform's own operation for each project operation it has, by function name. */
const PLATFORM_OPERATIONS: ReadonlyMap<string, string> = new Map(
  operations.flatMap(({ id, platformOf }) => {
    return typeof platformOf === "string"
      ? [[functionName(platformOf), functionName(id)] as const]
      : [];
  }),
);

export function connectionOf(client: ZitadelClient): Connection {
  const { signal, timeoutMs } = client.client;
  if (signal === undefined || timeoutMs === undefined) {
    throw new Error("Only a client createZitadelClient made has a connection");
  }
  return {
    baseUrl: client.client.baseUrl,
    token: client.client.token,
    signal,
    timeoutMs,
    userAgent: client.client.userAgent,
  };
}

/**
 * Whether the run this client belongs to has been cancelled.
 *
 * @remarks
 * A read whose failure a service answers as an outcome rather than a throw —
 * what a removal left behind, which deployment won a race — must not answer one
 * when the person asked the command to stop: the failure is the cancellation,
 * and reporting it as an outcome would have the command carry on and exit as
 * though it had finished. Asking the signal rather than reading the error keeps
 * this out of the business of knowing what a cancellation looks like, which is
 * the command line's to say and not the backend's.
 *
 * A client the backend did not make — a double a test builds — belongs to no
 * run and is never cancelled.
 *
 * @param client - The client the read went through.
 * @returns True when the run was cancelled.
 */
export function isCancelled(client: ZitadelClient): boolean {
  return client.client.signal?.aborted === true;
}

export { pagedFunctions } from "@zitadel/api/client";
export type { OperationName } from "@zitadel/api/client";
