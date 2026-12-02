import { renderToString } from "@qwik.dev/core/server";
import { describe, expect, it } from "vitest";

import { SessionHarness } from "./session-harness";

describe("useSession() on the server", () => {
  it("renders loading and reads nothing", async () => {
    const { html } = await renderToString(<SessionHarness projectId="proj-ssr" />, {
      containerTagName: "div",
    });

    expect(html).toMatch(/<span[^>]*data-status[^>]*>loading<\/span>/);
    expect(html).toMatch(/<span[^>]*data-name[^>]*>none<\/span>/);
  });
});
