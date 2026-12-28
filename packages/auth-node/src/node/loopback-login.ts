import { createServer } from "node:http";
import type { AddressInfo } from "node:net";

import { ZitadelAuthError } from "../failure/failure.ts";
import type { ZitadelTokenSet } from "../grant/grant.ts";
import type { ZitadelLogin } from "../login/login.ts";
import type { ZitadelLoginStartOptions } from "../login/redirect.ts";

const waitMs = 5 * 60_000;

export interface ZitadelLoopbackOptions {
  /**
   * Opens the browser at the login address.
   */
  readonly open: (url: string) => void | Promise<void>;
  readonly request?: ZitadelLoginStartOptions | undefined;
  /**
   * Stops the wait. Without one it ends after five minutes.
   */
  readonly signal?: AbortSignal | undefined;
}

/**
 * Logs in a command-line tool through the browser of the same computer, RFC 8252.
 *
 * @example
 * ```ts
 * const tokens = await new ZitadelLoopbackLogin(auth.login).login({ open: openBrowser });
 * ```
 */
export class ZitadelLoopbackLogin {
  readonly #login: ZitadelLogin;

  constructor(login: ZitadelLogin) {
    this.#login = login;
  }

  /**
   * Waits for the answer on a port of the loopback address.
   *
   * @throws ZitadelAuthError `try_again` when the wait ends, `login_refused`
   * when the browser cannot be opened, and the errors of a login.
   */
  async login(options: ZitadelLoopbackOptions): Promise<ZitadelTokenSet> {
    const signal = options.signal ?? AbortSignal.timeout(waitMs);
    let state: string | undefined;
    let answer: (params: URLSearchParams) => void = () => undefined;
    const answered = new Promise<URLSearchParams>((resolve, reject) => {
      answer = resolve;
      const stop = () => reject(new ZitadelAuthError("try_again", {}, { cause: signal.reason }));
      signal.addEventListener("abort", stop, { once: true });
      if (signal.aborted) {
        stop();
      }
    });
    // The wait can end before anything waits for it.
    answered.catch(() => undefined);
    const server = createServer((request, response) => {
      const url = new URL(`http://127.0.0.1${request.url ?? "/"}`);
      // Other requests to the port do not end the login.
      if (url.pathname !== "/callback" || url.searchParams.get("state") !== state) {
        response.writeHead(404).end();
        return;
      }
      response.writeHead(200, { "content-type": "text/plain", connection: "close" });
      response.end("You can close this window and return to the terminal.\n");
      answer(url.searchParams);
    });
    try {
      await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
      const redirectUrl = `http://127.0.0.1:${(server.address() as AddressInfo).port}/callback`;
      const { location, attempt } = await this.#login.prepare(options.request ?? {}, redirectUrl, {
        signal,
      });
      state = attempt.state;
      try {
        await options.open(location.href);
      } catch (cause) {
        throw new ZitadelAuthError("login_refused", {}, { cause });
      }
      const params = await answered;
      const { set } = await this.#login.accept(params, attempt, redirectUrl, { signal });
      return set;
    } catch (cause) {
      // The wait can also end before the browser is opened.
      if (cause === signal.reason) {
        throw new ZitadelAuthError("try_again", {}, { cause });
      }
      throw cause;
    } finally {
      server.close();
      server.closeIdleConnections();
    }
  }
}
