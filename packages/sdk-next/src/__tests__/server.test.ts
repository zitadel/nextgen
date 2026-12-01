import { describe, expect, expectTypeOf, it } from "vitest";

import type {
  ZitadelAuthOptions,
  ZitadelAuthResult,
  ZitadelAuthState,
  ZitadelMiddlewareOptions,
  ZitadelAuthSession,
  ZitadelUnauthState,
} from "../server";

import { getAuth, ZitadelProvider } from "../server";

describe("server entry", () => {
  // A Server Component imports `getAuth` and the types it answers with from one
  // place, as it does with every other server SDK.
  it("exports the types its helpers answer with", () => {
    expectTypeOf(getAuth).returns.resolves.toEqualTypeOf<ZitadelAuthResult>();
    expectTypeOf<ZitadelAuthState["session"]>().toEqualTypeOf<ZitadelAuthSession>();
    expectTypeOf<ZitadelUnauthState["session"]>().toEqualTypeOf<null>();
    expectTypeOf<ZitadelAuthOptions["audience"]>().toEqualTypeOf<
      ZitadelMiddlewareOptions["audience"]
    >();
  });

  it("loads and exports the server helpers", () => {
    expect(getAuth).toBeTypeOf("function");
    expect(ZitadelProvider).toBeTypeOf("function");
  });
});
