import { it as mockIt } from "@zitadel/api-mock/vitest";
import { createApp, toWebHandler } from "h3";
import { HttpResponse, http } from "msw";
import { afterEach, describe, expect, expectTypeOf, it, vi } from "vitest";

import type {
  ZitadelAuthResult,
  ZitadelAuthState,
  ZitadelAuthSession,
  ZitadelUnauthState,
} from "../server";

import { createZitadelMiddleware, getAuth } from "../server";

describe("server entry", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  // A server route imports its helpers and their types from one place, as it
  // does with every other server SDK.
  it("exports the types its helpers answer with", () => {
    expectTypeOf(getAuth).returns.toEqualTypeOf<ZitadelAuthResult>();
    expectTypeOf<ZitadelAuthState["session"]>().toEqualTypeOf<ZitadelAuthSession>();
    expectTypeOf<ZitadelUnauthState["session"]>().toEqualTypeOf<null>();
  });

  // `useRuntimeConfig().zitadel.url` is "" until a value sets it, and the
  // documented hand-written middleware passes it straight in.
  mockIt(
    "reads ZITADEL_URL when the middleware is given the empty url the runtime config holds",
    async ({ server }) => {
      vi.stubEnv("ZITADEL_URL", "http://runtime.test");
      const requests: Request[] = [];
      server.use(
        http.all("http://runtime.test/*", ({ request }) => {
          requests.push(request);
          return HttpResponse.json({});
        }),
      );
      const app = createApp();
      app.use(createZitadelMiddleware({ url: "" }));

      await toWebHandler(app)(new Request("http://localhost:3000/__nextgen/flows"));

      expect(requests.map((request) => request.url)).toEqual(["http://runtime.test/flows"]);
    },
  );
});
