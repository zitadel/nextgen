import { get } from "svelte/store";
import { afterEach, beforeEach, describe, expect, it } from "vitest";

import { zitadelUser } from "../../lib/hooks/user";

beforeEach(() => {});

afterEach(() => {});

describe("zitadelUser()", () => {
  it("holds the user fields and refresh in each value", () => {
    expect(Object.keys(get(zitadelUser({ projectId: "t1-0" }))).sort()).toEqual([
      "error",
      "isRefreshing",
      "refresh",
      "status",
      "user",
    ]);
  });
});
