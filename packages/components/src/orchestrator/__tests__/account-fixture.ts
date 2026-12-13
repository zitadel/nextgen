import { _resetConfigForTesting, configureZitadel } from "@zitadel/api/config";
import { applySession, clearSession, setupMockHandlers } from "@zitadel/api-mock";
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { expect, test, vi } from "vitest";

import "../zitadel-my-details.js";
import "../zitadel-my-accounts.js";
import "../zitadel-my-apps.js";
import "../zitadel-my-passkeys.js";
import "../zitadel-my-deletion.js";
import "../zitadel-my-password.js";
import "../zitadel-my-sessions.js";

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
 * What a test of one `<zitadel-my-*>` element is given: the mock API, to add the element's own
 * endpoints to, and a way to mount the element.
 */
export const accountTest = test.extend<{
  api: ReturnType<typeof signedInApi>;
  mount: (tag: keyof HTMLElementTagNameMap) => HTMLElement;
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
    await use((tag) => {
      host.innerHTML = `<${tag}></${tag}>`;
      return host.firstElementChild as HTMLElement;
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
