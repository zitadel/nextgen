/**
 * The `getMe` contract (`@zitadel/server-sdk-contract/me`) for SvelteKit: this file is the glue
 * between its cases and a request that the hook from `createZitadelHandle` judged.
 */

import type { RequestEvent } from "@sveltejs/kit";
import type { ZitadelMe } from "@zitadel/sdk-core/me";
import type { GetMeRequest } from "@zitadel/server-sdk-contract/me";

import { sessionCookieName } from "@zitadel/sdk-core/middleware";
import { describeGetMe } from "@zitadel/server-sdk-contract/me";

import { createZitadelHandle } from "../handle";
import { getMe } from "../me";

/**
 * Serves one request through the hook, as SvelteKit does, and calls `getMe` with its event.
 *
 * @param request - The backend, the project and the session of the request.
 * @returns What `getMe` resolved with for the request.
 */
async function readMe({ url, projectId, token }: GetMeRequest): Promise<ZitadelMe | null> {
  const jar = new Map<string, string>(
    token === null ? [] : [[sessionCookieName({ projectId, secure: false }), token]],
  );
  const event = {
    url: new URL("http://localhost:3000/account"),
    request: new Request("http://localhost:3000/account"),
    cookies: {
      get: (name: string) => {
        return jar.get(name);
      },
      set: (name: string, value: string) => {
        jar.set(name, value);
      },
      delete: (name: string) => {
        jar.delete(name);
      },
    },
    locals: {},
  } as unknown as RequestEvent;
  await createZitadelHandle({ url, projectId })({
    event,
    resolve: async () => {
      return new Response(null, { status: 204 });
    },
  });
  return getMe(event);
}

describeGetMe({ readMe });
