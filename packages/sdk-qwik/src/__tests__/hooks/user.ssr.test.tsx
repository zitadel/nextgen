import { renderToString } from "@qwik.dev/core/server";
import { describe, expect, it } from "vitest";

import { UserHarness } from "./user-harness";

describe("useUser()", () => {
  it("renders the loading status on the server", async () => {
    const { html } = await renderToString(<UserHarness />, {
      containerTagName: "div",
    });

    expect(html).toMatch(/<span[^>]*data-status[^>]*>loading<\/span>/);
    expect(html).toMatch(/<span[^>]*data-name[^>]*>none<\/span>/);
  });
});
