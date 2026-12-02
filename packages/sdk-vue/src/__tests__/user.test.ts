import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { effectScope } from "vue";

import { useUser } from "../index";

beforeEach(() => {});

afterEach(() => {});

describe("useUser()", () => {
  it("throws the stable code outside a component or an effect scope", () => {
    expect(() => useUser({ projectId: "t0-0" })).toThrowError(
      expect.objectContaining({ code: "E_ZITADEL_HOOK_OUTSIDE_COMPONENT" }),
    );
  });

  it("returns a ref per user field and refresh", () => {
    const scope = effectScope();

    const user = scope.run(() => useUser({ projectId: "t2-0" }));
    scope.stop();

    expect(Object.keys(user ?? {}).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "status",
      "user",
    ]);
  });
});
