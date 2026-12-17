import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it as baseIt } from "@zitadel/api-mock/vitest-browser";

/**
 * The project the account elements of the browser tests belong to.
 */
const PROJECT_ID = "proj_demo";

/**
 * A browser test that mounts an account element before each test, and removes it after.
 *
 * @param tag - The tag of the account element to mount, or nothing when the tests mount their own.
 * @param options - The address hash to set before the element mounts.
 * @returns The test function, which every test of the file uses in place of `it`.
 */
export function accountBrowserTest<K extends keyof HTMLElementTagNameMap>(
  tag: K | undefined,
  options: { readonly hash?: string } = {},
) {
  return baseIt.extend({
    mounted: [
      // biome-ignore lint/correctness/noEmptyPattern: Vitest reads a fixture's dependencies from this.
      async ({}, use) => {
        _resetConfigForTesting();
        applySession({
          project_id: PROJECT_ID,
          user_id: "user_test",
        });
        if (options.hash !== undefined) {
          window.history.replaceState(null, "", options.hash);
        }
        const element = tag === undefined ? null : document.createElement(tag);
        if (element !== null) {
          Object.assign(element, {
            project: configureZitadel({
              proxyPath: "/__nextgen",
              projectId: PROJECT_ID,
            }),
          });
          document.body.appendChild(element);
        }
        await use(element);
        for (const leftover of document.querySelectorAll(tag ?? "zitadel-my-profile")) {
          leftover.remove();
        }
        document.querySelector("style[data-test]")?.remove();
        window.history.replaceState(null, "", window.location.pathname);
      },
      { auto: true },
    ],
  });
}
