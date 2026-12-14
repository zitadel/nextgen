/**
 * The `getMe` contract (`@zitadel/server-sdk-contract/me`) for SolidStart: this file is the glue
 * between its cases and a request that the middleware from `createZitadelMiddleware` judged.
 */

import type { ZitadelMe } from "@zitadel/sdk-core/me";
import type { GetMeRequest } from "@zitadel/server-sdk-contract/me";

import { sessionCookieName } from "@zitadel/sdk-core/middleware";
import { describeGetMe } from "@zitadel/server-sdk-contract/me";

import type { ZitadelSolidFetchEvent } from "../middleware";

import { getMe } from "../me";
import { createZitadelMiddleware } from "../middleware";

/**
 * Serves one request through the middleware, as SolidStart does, and calls `getMe` with its event.
 *
 * @param request - The backend, the project and the session of the request.
 * @returns What `getMe` resolved with for the request.
 */
async function readMe({ url, projectId, token }: GetMeRequest): Promise<ZitadelMe | null> {
  const cookie =
    token === null ? "" : `${sessionCookieName({ projectId, secure: false })}=${token}`;
  const event: ZitadelSolidFetchEvent = {
    request: new Request("http://localhost:3000/account", { headers: { cookie } }),
    locals: {},
    response: { headers: new Headers() },
  };
  await createZitadelMiddleware({ url, projectId }).onRequest[0]!(event);
  return getMe(event);
}

describeGetMe({ readMe });
