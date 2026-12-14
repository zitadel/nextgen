/**
 * The `getMe` contract (`@zitadel/server-sdk-contract/me`) for TanStack Start: this file is the
 * glue between its cases and the context that the middleware from `createZitadelRequestMiddleware`
 * hands a server function.
 */

import type { ZitadelMe } from "@zitadel/sdk-core/me";
import type { GetMeRequest } from "@zitadel/server-sdk-contract/me";

import { sessionCookieName } from "@zitadel/sdk-core/middleware";
import { describeGetMe } from "@zitadel/server-sdk-contract/me";

import { getMe } from "../me";
import { createZitadelRequestMiddleware } from "../middleware";

/**
 * Serves one request through the middleware, as TanStack Start does, and calls `getMe` with the
 * context the middleware hands on.
 *
 * @param request - The backend, the project and the session of the request.
 * @returns What `getMe` resolved with for the request.
 */
async function readMe({ url, projectId, token }: GetMeRequest): Promise<ZitadelMe | null> {
  const cookie =
    token === null ? "" : `${sessionCookieName({ projectId, secure: false })}=${token}`;
  const answers: (ZitadelMe | null)[] = [];
  await createZitadelRequestMiddleware({ url, projectId })({
    request: new Request("http://localhost:3000/account", { headers: { cookie } }),
    next: async (opts) => {
      answers.push(await getMe(opts?.context));
      return { response: new Response(null, { status: 204 }) };
    },
  });
  const [answer] = answers;
  if (answer === undefined) {
    throw new Error("The request never reached getMe");
  }
  return answer;
}

describeGetMe({ readMe });
