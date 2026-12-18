/**
 * The `getMe` contract (`@zitadel/server-sdk-contract/me`) for Remix: this file is the glue
 * between its cases and a request that the middleware from `createZitadelMiddleware` judged.
 */

import { RequestContext } from "remix/router";

import type { ZitadelMe } from "@zitadel/sdk-core/me";
import type { GetMeRequest } from "@zitadel/server-sdk-contract/me";

import { sessionCookieName } from "@zitadel/sdk-core/middleware";
import { describeGetMe } from "@zitadel/server-sdk-contract/me";

import { createZitadelMiddleware } from "../middleware";
import { getMe } from "../me";

/**
 * Serves one request through the middleware, as Remix does, and calls `getMe` with its context.
 *
 * @param request - The backend, the project and the session of the request.
 * @returns What `getMe` resolved with for the request.
 */
async function readMe({ url, projectId, token }: GetMeRequest): Promise<ZitadelMe | null> {
  const headers = new Headers();
  if (token !== null) {
    headers.set("cookie", `${sessionCookieName({ projectId, secure: false })}=${token}`);
  }
  const context = new RequestContext(new Request("http://localhost:3000/account", { headers }));
  await createZitadelMiddleware({ url, projectId })(context, async () => {
    return new Response(null, { status: 204 });
  });
  return getMe(context);
}

describeGetMe({ readMe });
