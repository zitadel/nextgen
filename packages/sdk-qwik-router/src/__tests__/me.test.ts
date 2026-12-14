/**
 * The `getMe` contract (`@zitadel/server-sdk-contract/me`) for Qwik Router: this file is the glue
 * between its cases and a request that the handler from `createZitadelOnRequest` judged.
 */

import type { ZitadelMe } from "@zitadel/sdk-core/me";
import type { GetMeRequest } from "@zitadel/server-sdk-contract/me";

import { sessionCookieName } from "@zitadel/sdk-core/middleware";
import { describeGetMe } from "@zitadel/server-sdk-contract/me";

import type { ZitadelQwikRequestEvent } from "../request-handler";

import { getMe } from "../me";
import { createZitadelOnRequest } from "../request-handler";

/**
 * Serves one request through the handler, as Qwik Router does, and calls `getMe` with its event.
 *
 * @param request - The backend, the project and the session of the request.
 * @returns What `getMe` resolved with for the request.
 */
async function readMe({ url, projectId, token }: GetMeRequest): Promise<ZitadelMe | null> {
  const jar = new Map<string, string>(
    token === null ? [] : [[sessionCookieName({ projectId, secure: false }), token]],
  );
  const ev = {
    request: new Request("http://localhost:3000/account"),
    url: new URL("http://localhost:3000/account"),
    sharedMap: new Map<string, unknown>(),
    clientConn: {},
    cookie: {
      get: (name: string) => {
        const value = jar.get(name);
        return value === undefined ? null : { value };
      },
      set: (name: string, value: string) => {
        jar.set(name, value);
      },
      delete: (name: string) => {
        jar.delete(name);
      },
    },
    headers: new Headers(),
  } as unknown as ZitadelQwikRequestEvent;
  await createZitadelOnRequest({ url, projectId })(ev);
  return getMe(ev);
}

describeGetMe({ readMe });
