import { renderToString } from "@qwik.dev/core/server";
import { describe, expect, it } from "vitest";

import { SessionHarness } from "./session-harness";

describe("useSession()", () => {
  it("renders the loading status on the server", async () => {
    const { html } = await renderToString(<SessionHarness />, {
      containerTagName: "div",
    });

    expect(html).toMatch(/<span[^>]*data-status[^>]*>loading<\/span>/);
    expect(html).toMatch(/<span[^>]*data-name[^>]*>none<\/span>/);
  });
});
