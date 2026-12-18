import { configureZitadel } from "@zitadel/api/config";
import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest";
import { describe, expect } from "vitest";

import { sessionStore, signOut } from "../session.js";

/**
 * The project every sign-out in this file is for. The proxy path is absolute, so the requests reach
 * the mock from Node.
 */
const PROJECT = configureZitadel({
  projectId: "sign-out-proj",
  proxyPath: "http://localhost/__nextgen",
});

const BOB = {
  project_id: PROJECT.projectId,
  user_id: "user-1",
  user: { user_id: "user-1", display: "Bob", identifier: "bob@example.com" },
};

/**
 * The page the tests stand on.
 */
const PAGE = "http://localhost/settings";

/**
 * The file's one `document`. The page's session store listens on the document it first saw, so
 * every test hands it the same one.
 */
const page = Object.assign(new EventTarget(), { baseURI: PAGE, URL: PAGE });

/**
 * `it` on a page, signed in as Bob: a `window` whose location is a plain object, so an assignment
 * to `href` is read back instead of navigating, the file's `document`, and the session store
 * holding Bob.
 */
const signedIn = it.extend<{ location: { href: string } }>({
  location: [
    async ({ mock: _mock }, use) => {
      const location = { href: PAGE };
      Reflect.set(globalThis, "window", { location });
      Reflect.set(globalThis, "document", page);
      applySession(BOB);
      await sessionStore().refresh();
      await use(location);
      Reflect.deleteProperty(globalThis, "window");
      Reflect.deleteProperty(globalThis, "document");
    },
    { auto: true },
  ],
});

describe("signOut()", () => {
  signedIn("revokes the session, and the session store reads signed out", async () => {
    await signOut();

    expect(await sessionStore().settled()).toMatchObject({
      status: "unauthenticated",
      session: null,
    });
  });

  signedIn.for([undefined, ""])(
    "stays on the page when redirectTo is %j",
    async (redirectTo, { location }) => {
      await signOut(redirectTo === undefined ? {} : { redirectTo });

      expect(location.href).toBe(PAGE);
    },
  );

  signedIn.for(["/", "/bye?from=settings", "https://www.example.com/"])(
    "navigates to %j once signed out",
    async (redirectTo, { location }) => {
      await signOut({ redirectTo });

      expect(location.href).toBe(redirectTo);
    },
  );

  signedIn("treats an already ended session as success", async ({ location }) => {
    applySession(null);

    await signOut({ redirectTo: "/bye" });

    expect(location.href).toBe("/bye");
  });

  signedIn.for(["javascript:alert(1)", "data:text/html,hello", "http://["])(
    "refuses redirectTo %j before touching the session",
    async (redirectTo, { location }) => {
      await expect(signOut({ redirectTo })).rejects.toMatchObject({
        code: "E_ZITADEL_NAVIGATION_REFUSED",
      });

      expect(location.href).toBe(PAGE);
      expect((await sessionStore().refresh()).status).toBe("authenticated");
    },
  );

  signedIn("rejects when the revoke fails, and does not navigate", async ({ location, mock }) => {
    mock.failNextSignOutWithNetworkError();

    await expect(signOut({ redirectTo: "/bye" })).rejects.toMatchObject({
      code: "E_ZITADEL_SIGN_OUT_FAILED",
      cause: expect.any(Error),
    });

    expect(location.href).toBe(PAGE);
    expect((await sessionStore().refresh()).status).toBe("authenticated");
  });

  signedIn("fires zitadel-signout on the document", async () => {
    const heard: unknown[] = [];
    page.addEventListener(
      "zitadel-signout",
      (event) => {
        heard.push({ detail: (event as CustomEvent<unknown>).detail, bubbles: event.bubbles });
      },
      { once: true },
    );

    await signOut();

    expect(heard).toEqual([
      {
        detail: { display: "Bob", identifier: "bob@example.com" },
        bubbles: true,
      },
    ]);
  });
});
