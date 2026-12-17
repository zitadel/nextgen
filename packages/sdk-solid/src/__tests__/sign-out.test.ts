import { applySession } from "@zitadel/api-mock";
import { it } from "@zitadel/api-mock/vitest-browser";
import { describe, expect } from "vitest";

import { configureZitadel, sessionStore, signOut } from "./sign-out.entry";

/**
 * `signOut()` as an app gets it from this SDK, in a real browser. This file is byte-identical in
 * every SDK; `sign-out.entry.ts` beside it names the SDK's own entry.
 */
const PROJECT = configureZitadel({ projectId: "sign-out-proj", proxyPath: "/__nextgen" });

/**
 * The listener signature of `zitadel-signout`, as far as these tests read it.
 */
type SignoutListener = (waitUntil: (work: Promise<void>) => void) => void;

/**
 * Calls `listener` for every `zitadel-signout` while `run` runs, and resolves with how many fired.
 */
async function countSignouts(
  run: () => Promise<unknown>,
  listener: SignoutListener = () => {},
): Promise<number> {
  let fired = 0;
  const handle = (event: Event): void => {
    fired += 1;
    listener((event as CustomEvent<{ waitUntil: (work: Promise<void>) => void }>).detail.waitUntil);
  };
  document.addEventListener("zitadel-signout", handle);
  try {
    await run();
    return fired;
  } finally {
    document.removeEventListener("zitadel-signout", handle);
  }
}

/**
 * A target on the test page itself, so that navigating to it changes the hash and unloads nothing.
 */
function onThisPage(hash: string): string {
  return `${window.location.pathname}${window.location.search}${hash}`;
}

/**
 * `it` signed in as Bob, with the SDK's session store holding him.
 */
const signedIn = it.extend<{ session: undefined }>({
  session: [
    async ({ mock: _mock }, use) => {
      applySession({
        project_id: PROJECT.projectId,
        user_id: "user-1",
        user: { user_id: "user-1", display: "Bob", identifier: "bob@example.com" },
      });
      await sessionStore().refresh();
      try {
        await use(undefined);
      } finally {
        window.history.replaceState(null, "", onThisPage(""));
      }
    },
    { auto: true },
  ],
});

describe("signOut()", () => {
  signedIn("ends the session that the session store shows", async () => {
    const before = sessionStore().getSnapshot().status;

    await signOut();

    expect([before, (await sessionStore().settled()).status]).toEqual([
      "authenticated",
      "unauthenticated",
    ]);
  });

  signedIn("fires zitadel-signout once", async () => {
    expect(await countSignouts(() => signOut())).toBe(1);
  });

  signedIn("fires nothing when the user is already signed out", async () => {
    await signOut();

    expect(await countSignouts(() => signOut())).toBe(0);
  });

  signedIn("fires once for two calls made at the same time", async () => {
    expect(await countSignouts(() => Promise.all([signOut(), signOut()]))).toBe(1);
  });

  signedIn("can be called from a zitadel-signout listener", async () => {
    const nested: Promise<void>[] = [];

    const fired = await countSignouts(
      async () => {
        await signOut();
        await Promise.all(nested);
      },
      () => {
        nested.push(signOut());
      },
    );

    expect(fired).toBe(1);
  });

  signedIn("can be called whenever the session store shows signed out", async () => {
    const calls: Promise<void>[] = [];
    await signOut();
    await sessionStore().settled();

    const unsubscribe = sessionStore().subscribe((snapshot) => {
      if (snapshot.status === "unauthenticated" && calls.length < 3) {
        calls.push(signOut());
      }
    });
    try {
      await calls[0];
      await sessionStore().settled();
    } finally {
      unsubscribe();
    }

    expect(calls).toHaveLength(1);
  });

  signedIn("can be called whenever the session store shows an error", async ({ mock }) => {
    const calls: Promise<void>[] = [];
    applySession(null);
    mock.failNextSessionReadWithNetworkError();
    await sessionStore().refresh();
    mock.failNextSessionReadWithNetworkError();

    const unsubscribe = sessionStore().subscribe((snapshot) => {
      if (snapshot.error !== null && calls.length < 3) {
        calls.push(signOut());
      }
    });
    try {
      await calls[0];
      await sessionStore().settled();
    } finally {
      unsubscribe();
    }

    expect(calls).toHaveLength(1);
  });

  signedIn("waits for listener work before it navigates", async () => {
    const hashes: string[] = [];

    await countSignouts(
      () => signOut({ redirectTo: onThisPage("#signed-out") }),
      (waitUntil) => {
        waitUntil(
          (async () => {
            await sessionStore().refresh();
            hashes.push(window.location.hash);
          })(),
        );
      },
    );

    expect([...hashes, window.location.hash]).toEqual(["", "#signed-out"]);
  });

  signedIn("lets listener work await a signOut() that navigates", async () => {
    const hashes: string[] = [];

    await countSignouts(
      () => signOut(),
      (waitUntil) => {
        waitUntil(
          (async () => {
            await signOut({ redirectTo: onThisPage("#from-listener") });
            hashes.push(window.location.hash);
          })(),
        );
      },
    );

    expect([...hashes, window.location.hash]).toEqual(["", "#from-listener"]);
  });
});
