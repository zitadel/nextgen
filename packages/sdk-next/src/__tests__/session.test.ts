import { _resetConfigForTesting } from "@zitadel/api/config";
import type { ZitadelGetSessionOptions as CoreGetSessionOptions } from "@zitadel/sdk-core/session";

import { beforeEach, describe, expect, expectTypeOf, it } from "vitest";

import type { ZitadelGetSessionOptions } from "../session";

import { getSession } from "../session";

beforeEach(() => {
  _resetConfigForTesting();
});

describe("getSession()", () => {
  it("refuses to run server-side and points at auth()", async () => {
    await expect(getSession()).rejects.toThrow(/auth\(\)/);
    await expect(getSession()).rejects.toMatchObject({ code: "E_ZITADEL_SESSION_NO_BROWSER" });
  });
});

describe("ZitadelGetSessionOptions", () => {
  it("is the type of @zitadel/sdk-core", () => {
    expectTypeOf<ZitadelGetSessionOptions>().toEqualTypeOf<CoreGetSessionOptions>();
  });
});
