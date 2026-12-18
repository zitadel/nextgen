import type { APIContext } from "astro";

import { createZitadelMiddleware } from "@zitadel/sdk-astro/server";

import type { ZitadelMiddlewareOptions } from "@zitadel/sdk-core/middleware";

import { CLIENT_ADDRESS, describeEdgeServer } from "@zitadel/server-sdk-contract/edge";

/** Sends a request through the built middleware, the way Astro would, and returns the answer. */
async function serve(request: Request, options: ZitadelMiddlewareOptions): Promise<Response> {
  const context = {
    url: new URL(request.url),
    request,
    cookies: {
      get: () => undefined,
      has: () => false,
      set: () => {},
      delete: () => {},
    },
    locals: {},
    params: {},
    isPrerendered: false,
    clientAddress: CLIENT_ADDRESS,
  } as unknown as APIContext;
  return createZitadelMiddleware(options)(context, async () => new Response("ok"));
}

describeEdgeServer(serve);
