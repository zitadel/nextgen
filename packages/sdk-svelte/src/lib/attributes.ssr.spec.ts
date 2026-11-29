import { describe, expect, it } from "vitest";

import { onClient } from "./attributes";

describe("onClient", () => {
  it("returns undefined where there is no document", () => {
    expect(onClient({ projectId: "p" })).toBeUndefined();
  });
});
