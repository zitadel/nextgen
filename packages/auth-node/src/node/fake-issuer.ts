import { createServer, type Server } from "node:http";
import type { AddressInfo } from "node:net";

import { fakeSigner, ZitadelFixedClock } from "../testkit/fakes.ts";
import { ZitadelFakeIssuer as ZitadelInProcessIssuer } from "../testkit/issuer.ts";
import { toNodeHandler } from "./node-handler.ts";

// An application on a real port reads the system time, so this server does too.
class RunningClock extends ZitadelFixedClock {
  #ahead = 0;

  override now(): Date {
    return new Date(Date.now() + this.#ahead);
  }

  override advance(seconds: number): void {
    this.#ahead += seconds * 1000;
  }
}

/**
 * The fake login server on a real port, for tests with a browser.
 *
 * @example
 * ```ts
 * await using issuer = await ZitadelFakeIssuer.listen();
 * const auth = new ZitadelAuth(issuer.config());
 * ```
 */
export class ZitadelFakeIssuer extends ZitadelInProcessIssuer {
  #server: Server | undefined;

  /**
   * Opens a free port of the loopback address.
   */
  static async listen(): Promise<ZitadelFakeIssuer> {
    let issuer: ZitadelFakeIssuer | undefined;
    const server = createServer((request, response) => {
      void toNodeHandler((incoming) => (issuer as ZitadelFakeIssuer).fetch(incoming))(
        request,
        response,
      );
    });
    await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
    const { port } = server.address() as AddressInfo;
    issuer = new ZitadelFakeIssuer(
      await fakeSigner(),
      `http://127.0.0.1:${port}`,
      new RunningClock(),
    );
    issuer.#server = server;
    return issuer;
  }

  async close(): Promise<void> {
    const server = this.#server;
    this.#server = undefined;
    server?.closeAllConnections();
    await new Promise<void>((done) => (server ? server.close(() => done()) : done()));
  }

  [Symbol.asyncDispose](): Promise<void> {
    return this.close();
  }
}
