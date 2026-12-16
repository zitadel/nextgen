import { describe, expect, it } from "vitest";

/**
 * Checks that a server render of `ZitadelSignedIn` around `signed-in content` and
 * `ZitadelSignedOut` around `signed-out content` shows neither.
 *
 * @param render - Renders both components on the server and returns the markup a visitor is shown.
 */
export function describeSessionComponentsServerRender(render: () => Promise<string>): void {
  describe("ZitadelSignedIn and ZitadelSignedOut on the server", () => {
    it.each(["signed-in content", "signed-out content"])("do not show the %s", async (content) => {
      expect(await render()).not.toContain(content);
    });
  });
}
