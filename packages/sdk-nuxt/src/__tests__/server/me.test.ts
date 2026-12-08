/**
 * The `getMe` contract (`@zitadel/server-sdk-contract/me`) for Nuxt: this file is the glue between
 * its cases and an H3 app that runs the module's middleware before a handler.
 */

import type { ZitadelMe } from "@zitadel/sdk-core/me";
import type { GetMeRequest } from "@zitadel/server-sdk-contract/me";

import { sessionCookieName } from "@zitadel/sdk-core/middleware";
import { describeGetMe } from "@zitadel/server-sdk-contract/me";
import { createApp, toWebHandler } from "h3";

import { getMe } from "../../runtime/server/me";
import { createZitadelMiddleware } from "../../runtime/server/middleware";

/**
 * Serves one request through the middleware and a handler that calls `getMe`, as Nitro does.
 *
 * @param request - The backend, the project and the session of the request.
 * @returns What `getMe` resolved with inside the handler.
 */
async function readMe({ url, projectId, token }: GetMeRequest): Promise<ZitadelMe | null> {
  const cookie =
    token === null ? "" : `${sessionCookieName({ projectId, secure: false })}=${token}`;
  const answers: (ZitadelMe | null)[] = [];
  const app = createApp();
  app.use(createZitadelMiddleware({ url, projectId }));
  app.use(async (event) => {
    answers.push(await getMe(event));
    return { ok: true };
  });
  await toWebHandler(app)(
    new Request("http://localhost:3000/account", { headers: { host: "localhost:3000", cookie } }),
  );
  const [answer] = answers;
  if (answer === undefined) {
    throw new Error("The request never reached getMe");
  }
  return answer;
}

describeGetMe({ readMe });
