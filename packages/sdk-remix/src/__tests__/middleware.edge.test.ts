import { RequestContext } from "remix/router";

import { createZitadelMiddleware } from "@zitadel/sdk-remix/server";

import type { ZitadelMiddlewareOptions } from "@zitadel/sdk-core/middleware";

import { CLIENT_ADDRESS, describeEdgeServer } from "@zitadel/server-sdk-contract/edge";

/**
 * The key the harness installs the client address under, as `context.clientAddress`.
 */
const CLIENT_ADDRESS_KEY = {};

/**
 * Sends a request through the built middleware, the way Remix does, and returns the answer.
 *
 * @param request - The request to serve.
 * @param options - The options of the middleware.
 * @returns The response the middleware gives.
 */
async function serve(request: Request, options: ZitadelMiddlewareOptions): Promise<Response> {
  const context = new RequestContext(request);
  context.set(CLIENT_ADDRESS_KEY, CLIENT_ADDRESS, { property: "clientAddress" });
  return createZitadelMiddleware(options)(context, async () => new Response("ok"));
}

describeEdgeServer(serve);
