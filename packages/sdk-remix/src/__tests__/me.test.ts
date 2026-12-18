/**
 * The `getMe` contract (`@zitadel/server-sdk-contract/me`) for Astro: this file is the glue
 * between its cases and a request that the middleware from `createZitadelMiddleware` judged.
 */

import type { APIContext } from "astro";
import type { ZitadelMe } from "@zitadel/sdk-core/me";
import type { GetMeRequest } from "@zitadel/server-sdk-contract/me";

import { sessionCookieName } from "@zitadel/sdk-core/middleware";
import { describeGetMe } from "@zitadel/server-sdk-contract/me";

import { createZitadelMiddleware } from "../middleware";
import { getMe } from "../me";

/**
 * Serves one request through the middleware, as Astro does, and calls `getMe` with its event.
 *
 * @param request - The backend, the project and the session of the request.
 * @returns What `getMe` resolved with for the request.
 */
async function readMe({ url, projectId, token }: GetMeRequest): Promise<ZitadelMe | null> {
  const jar = new Map<string, string>(
    token === null ? [] : [[sessionCookieName({ projectId, secure: false }), token]],
  );
  const context = {
    url: new URL("http://localhost:3000/account"),
    request: new Request("http://localhost:3000/account"),
    cookies: {
      get: (name: string) => {
        const value = jar.get(name);
        return value === undefined ? undefined : { value };
      },
    },
    locals: {},
    isPrerendered: false,
  } as unknown as APIContext;
  await createZitadelMiddleware({ url, projectId })(context, async () => {
    return new Response(null, { status: 204 });
  });
  return getMe(context);
}

describeGetMe({ readMe });
