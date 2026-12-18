import { it } from "@zitadel/api-mock/vitest-browser";
import { afterEach, describe, expect, vi } from "vitest";

import { onClient } from "../../lib/attributes";

describe("onClient", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("returns the value in a browser", () => {
    const value = { projectId: "p" };

    expect(onClient(value)).toBe(value);
  });
});
