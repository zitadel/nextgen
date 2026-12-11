import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession, clearSession, setupMockHandlers } from "@zitadel/api-mock";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { expect, test, vi } from "vitest";

import "../zitadel-account.js";
import type { ZitadelAccount } from "../zitadel-account.js";

const API_BASE = "https://account.test.invalid";

/**
 * Starts a mock API that knows a signed-in user and hands out a CSRF token.
 *
 * @returns The listening server.
 */
function signedInApi() {
  const server = setupServer(
    http.get("*/sessions/me/csrf", () => {
      return HttpResponse.json({ csrf_token: "csrf_test" });
    }),
    ...setupMockHandlers().handlers,
  );
  server.listen({ onUnhandledRequest: "error" });
  return server;
}

/**
 * What a test of one `<zitadel-account>` section is given: the mock API, to add the section's own
 * endpoints to, and a way to mount the element on that section.
 */
export const accountTest = test.extend<{
  api: ReturnType<typeof signedInApi>;
  mount: (section: string) => ZitadelAccount;
}>({
  // biome-ignore lint/correctness/noEmptyPattern: Vitest reads a fixture's dependencies from this.
  api: async ({}, use) => {
    _resetConfigForTesting();
    configureZitadel({ proxyPath: API_BASE, projectId: "test" });
    applySession({
      project_id: "test",
      user_id: "user_test",
      user: {
        user_id: "user_test",
        identifier: "alice@acme.com",
        identifier_property: "email",
      },
    });
    const server = signedInApi();
    await use(server);
    clearSession();
    server.close();
  },
  // biome-ignore lint/correctness/noEmptyPattern: Vitest reads a fixture's dependencies from this.
  mount: async ({}, use) => {
    const host = document.createElement("div");
    document.body.appendChild(host);
    await use((section) => {
      host.innerHTML = `<zitadel-account section="${section}"></zitadel-account>`;
      return host.firstElementChild as ZitadelAccount;
    });
    host.remove();
  },
});

/**
 * Waits until the element's shadow root holds a node that matches the selector.
 *
 * @param element - The mounted element.
 * @param selector - The node to find.
 * @returns The node.
 */
export async function found<T extends Element = HTMLElement>(
  element: Element,
  selector: string,
): Promise<T> {
  return vi.waitFor(() => {
    const node = element.shadowRoot?.querySelector<T>(selector);
    expect(node, selector).toBeTruthy();
    return node as T;
  });
}

/**
 * Waits until the node that matches the selector reads as expected.
 *
 * @param element - The mounted element.
 * @param selector - The node to read.
 * @param expected - Its text, trimmed.
 */
export async function shows(element: Element, selector: string, expected: string): Promise<void> {
  await vi.waitFor(() => {
    expect(element.shadowRoot?.querySelector(selector)?.textContent?.trim()).toBe(expected);
  });
}
