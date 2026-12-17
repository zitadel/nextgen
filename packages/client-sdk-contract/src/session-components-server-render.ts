import { describe, expect, it } from "vitest";

import { SIGNED_IN_CONTENT, SIGNED_OUT_CONTENT } from "./session-components";

/** The text every SDK's glue renders beside the two components, to prove the render produced markup. */
export const RENDERED_CONTENT = "rendered content";

/**
 * Checks that a server render of `ZitadelSignedIn` around {@link SIGNED_IN_CONTENT} and
 * `ZitadelSignedOut` around {@link SIGNED_OUT_CONTENT} shows neither.
 *
 * @param render - Renders {@link RENDERED_CONTENT} and both components on the server and returns
 *   the markup a visitor is shown.
 */
export function describeSessionComponentsServerRender(render: () => Promise<string>): void {
  describe("ZitadelSignedIn and ZitadelSignedOut on the server", () => {
    it.each([SIGNED_IN_CONTENT, SIGNED_OUT_CONTENT])("do not show the %s", async (content) => {
      const html = await render();

      expect(html).toContain(RENDERED_CONTENT);
      expect(html).not.toContain(content);
    });
  });
}
