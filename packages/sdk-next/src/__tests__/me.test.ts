/**
 * The `getMe` contract (`@zitadel/server-sdk-contract/me`) for Next.js: this file is the glue
 * between its cases and a Route Handler that Next.js's own route module runs, so `headers()` reads
 * the request the way it does in an app.
 */

import type { ZitadelMe } from "@zitadel/sdk-core/me";
import type { GetMeRequest } from "@zitadel/server-sdk-contract/me";

import { describeGetMe } from "@zitadel/server-sdk-contract/me";
import { AppRouteRouteModule } from "next/dist/server/route-modules/app-route/module.js";
import { NextRequest } from "next/server";

import { getMe } from "../me";

/**
 * What Next.js hands a Route Handler's module besides the request.
 */
const CONTEXT = {
  params: undefined,
  previewProps: {
    previewModeId: "preview",
    previewModeSigningKey: "preview",
    previewModeEncryptionKey: "preview",
  },
  renderOpts: { experimental: {}, supportsDynamicResponse: true },
  sharedContext: { buildId: "test" },
} as unknown as Parameters<AppRouteRouteModule["handle"]>[1];

/**
 * Serves one request through a Route Handler that calls `getMe`, as the middleware hands it on: the
 * session token in the internal header the middleware tunnels it in.
 *
 * @param request - The backend, the project and the session of the request.
 * @returns What `getMe` resolved with inside the Route Handler.
 */
async function readMe({ url, projectId, token }: GetMeRequest): Promise<ZitadelMe | null> {
  const answers: (ZitadelMe | null)[] = [];
  const route = new AppRouteRouteModule({
    definition: {
      kind: "APP_ROUTE",
      page: "/account/route",
      pathname: "/account",
      filename: "route",
      bundlePath: "app/account/route",
    },
    userland: () => {
      return {
        // biome-ignore lint/correctness/noComponentHookFactories: a Route Handler, not a React component; Next.js requires the name GET
        GET: async () => {
          answers.push(await getMe({ url, projectId }));
          return new Response(null, { status: 204 });
        },
      };
    },
    distDir: ".next",
    relativeProjectDir: "",
    resolvedPagePath: "app/account/route.ts",
    nextConfigOutput: undefined,
  } as unknown as ConstructorParameters<typeof AppRouteRouteModule>[0]);
  const headers: Record<string, string> = token === null ? {} : { "x-zitadel-auth-token": token };
  const response = await route.handle(
    new NextRequest("http://localhost:3000/account", { headers }),
    CONTEXT,
  );
  if (response.status !== 204) {
    throw new Error(`The Route Handler answered ${response.status}: ${await response.text()}`);
  }
  const [answer] = answers;
  if (answer === undefined) {
    throw new Error("The request never reached getMe");
  }
  return answer;
}

describeGetMe({ readMe });
