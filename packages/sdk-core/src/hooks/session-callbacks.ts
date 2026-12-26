import { Session } from "@zitadel/components/session";

import { getZitadelConfig, ZITADEL_CONFIGURED_EVENT } from "../config.js";
import type { ZitadelClientSession } from "../middleware.js";
import {
  sessionGate,
  sessionStore,
  type ZitadelSessionSnapshot,
  type ZitadelSessionStore,
} from "./session-store.js";
import { onPage } from "./store.js";

/**
 * Which change of the session a callback hears.
 *
 * @internal
 */
export type ZitadelSessionTransition = "signed-in" | "signed-out";

/**
 * The callbacks of one store, and the one subscription that serves them all.
 *
 * One subscription per store runs every signed-out callback before any signed-in callback for the same
 * snapshot, so an app that registered them in either order sees a switch of user as a sign-out and then
 * a sign-in.
 */
interface Watchers {
  /**
   * The signed-out callbacks.
   */
  readonly out: Set<(snapshot: ZitadelSessionSnapshot) => void>;
  /**
   * The signed-in callbacks.
   */
  readonly in: Set<(snapshot: ZitadelSessionSnapshot) => void>;
  /**
   * Releases the subscription and the listeners, or `null` while nothing listens.
   */
  stop: (() => void) | null;
  /**
   * The last settled answer, or `null` before the first one.
   */
  gate: ReturnType<typeof sessionGate>;
  /**
   * The user of the last settled answer.
   */
  userId: string | null;
  /**
   * The user whose sign-out ended the page project's session while the store still shows them.
   */
  ended: string | null;
  /**
   * Whether a sign-in flow finished while no answer was known yet.
   */
  completed: boolean;
}

/**
 * The watchers of each store.
 */
const watched = new WeakMap<ZitadelSessionStore, Watchers>();

/**
 * Listens for the end of the page project's session, such as a `signOut({ redirectTo })` that leaves the
 * page and keeps the store showing the user until it is gone.
 *
 * @param listener - Called once for each ended session.
 * @returns The function that stops listening.
 */
function pageEnds(listener: () => void): () => void {
  const project = getZitadelConfig();
  if (!project?.projectId) {
    return () => {};
  }
  const session: Partial<Pick<Session, "onEnded">> = Session.of(project);
  if (typeof session.onEnded !== "function") {
    return () => {};
  }
  return session.onEnded(listener);
}

/**
 * Calls each callback of the set. A callback that throws is reported with `console.error` and stops
 * neither the others nor the store.
 *
 * @param callbacks - The callbacks to call.
 * @param snapshot - The snapshot that shows the change.
 * @param name - The function the callbacks were registered with, for the report.
 */
function callAll(
  callbacks: Set<(snapshot: ZitadelSessionSnapshot) => void>,
  snapshot: ZitadelSessionSnapshot,
  name: string,
): void {
  for (const callback of [...callbacks]) {
    try {
      callback(snapshot);
    } catch (error) {
      console.error(`[zitadel] an ${name} callback threw:`, error);
    }
  }
}

/**
 * Calls `callback` when the session of the store changes from one settled answer to the other.
 *
 * The first settled answer only sets the starting point, so a page that loads signed in or signed out
 * calls nothing. The one exception is a sign-in flow that finishes after the first read failed: the
 * next answer then counts as a sign-in. `loading` and `error` snapshots change nothing.
 *
 * A change from one user straight to another counts as a sign-out followed by a sign-in: every
 * signed-out callback runs first, while the snapshot already shows the new user, and then every
 * signed-in callback.
 *
 * A sign-out that leaves the page is reported when the page project's own session ends, because the
 * store keeps showing the user until the page is gone. The store's refreshing snapshots of that user, and the
 * ones that a failed read keeps, are ignored. A successful read that shows the user again counts as a new sign-in.
 *
 * A callback that throws is reported with `console.error` and stops neither the other callbacks nor
 * the store.
 *
 * @param store - The session store to watch.
 * @param transition - The change to listen for.
 * @param callback - Called with the snapshot that shows the change.
 * @param events - Where `zitadel-flow-complete` and the configuration event arrive; the page's `document`.
 * @param ends - Listens for the end of the page project's session; the page's own `Session` unless a test passes one.
 * @returns The function that stops listening.
 *
 * @internal
 *
 * @example
 * ```ts
 * import { createSessionStore } from "@zitadel/sdk-core/session";
 * import { watchSessionTransition } from "@zitadel/sdk-core/session";
 *
 * const events = new EventTarget();
 * const store = createSessionStore({
 *   config: () => ({ projectId: "my-project", proxyPath: "/__nextgen" }),
 *   events,
 * });
 * const stop = watchSessionTransition(
 *   store,
 *   "signed-out",
 *   () => {
 *     console.log("signed out");
 *   },
 *   events,
 * );
 * stop();
 * ```
 */
export function watchSessionTransition(
  store: ZitadelSessionStore,
  transition: ZitadelSessionTransition,
  callback: (snapshot: ZitadelSessionSnapshot) => void,
  events: EventTarget = document,
  ends: (listener: () => void) => () => void = pageEnds,
): () => void {
  let watchers = watched.get(store);
  if (!watchers) {
    watchers = {
      out: new Set(),
      in: new Set(),
      stop: null,
      gate: null,
      userId: null,
      ended: null,
      completed: false,
    };
    watched.set(store, watchers);
  }
  const mine = watchers;
  const set = transition === "signed-in" ? mine.in : mine.out;
  const entry = (snapshot: ZitadelSessionSnapshot): void => {
    callback(snapshot);
  };
  set.add(entry);
  if (mine.stop === null) {
    const leaving = (): void => {
      if (mine.gate !== "signed-in") {
        return;
      }
      mine.ended = mine.userId;
      mine.gate = "signed-out";
      mine.userId = null;
      callAll(mine.out, store.getSnapshot(), "onSignedOut");
    };
    const completing = (): void => {
      mine.completed = mine.gate === null && store.getSnapshot().status === "error";
    };
    let release = ends(leaving);
    const configured = (): void => {
      release();
      release = ends(leaving);
    };
    events.addEventListener("zitadel-flow-complete", completing);
    events.addEventListener(ZITADEL_CONFIGURED_EVENT, configured);
    const unsubscribe = store.subscribe((snapshot) => {
      const gate = sessionGate(snapshot);
      if (gate === null) {
        return;
      }
      const before = mine.gate;
      const userId = snapshot.session?.userId ?? null;
      const leftover =
        (snapshot.isRefreshing || snapshot.error !== null) &&
        gate === "signed-in" &&
        mine.ended !== null &&
        userId === mine.ended;
      if (leftover) {
        return;
      }
      mine.ended = null;
      const switched = before === "signed-in" && gate === "signed-in" && mine.userId !== userId;
      mine.gate = gate;
      mine.userId = userId;
      const completed = before === null && gate === "signed-in" && mine.completed;
      mine.completed = false;
      if (!completed && (before === null || (before === gate && !switched))) {
        return;
      }
      if (gate === "signed-out" || switched) {
        callAll(mine.out, snapshot, "onSignedOut");
      }
      if (gate === "signed-in") {
        callAll(mine.in, snapshot, "onSignedIn");
      }
    });
    mine.stop = () => {
      release();
      events.removeEventListener("zitadel-flow-complete", completing);
      events.removeEventListener(ZITADEL_CONFIGURED_EVENT, configured);
      unsubscribe();
      mine.stop = null;
      mine.gate = null;
      mine.userId = null;
      mine.ended = null;
      mine.completed = false;
    };
  }
  return () => {
    set.delete(entry);
    if (mine.in.size === 0 && mine.out.size === 0) {
      mine.stop?.();
    }
  };
}

/**
 * Calls `callback` each time the user signs in while the page is open.
 *
 * It listens to the page's session store, so a sign-in is reported once however it happens: by the widgets, in another tab of the site, or by a session read that finds a user the
 * page did not show before. It is not called for a page that loads already signed in, nor while the
 * session is `loading` or in `error`. The callback receives the session as the store holds it. When one
 * user turns straight into another, `onSignedOut` runs first and then `onSignedIn`.
 *
 * Call it before or after `configureZitadel()`: it starts listening once the project is known. A
 * callback that throws is reported with `console.error` and stops neither the other callbacks nor the
 * store. It does not change what the session store, the hooks or the widgets show.
 *
 * It is a function, not a hook: call it from any code in the browser and keep the returned function to
 * stop listening. On a server, and in a runtime with no `document`, it does nothing and returns a
 * function that does nothing.
 *
 * @param callback - Called with the session of the user who signed in.
 * @returns The function that stops listening.
 *
 * @example
 * ```ts
 * import { onSignedIn } from "@zitadel/sdk-core/session";
 *
 * const unsubscribe = onSignedIn((session) => {
 *   console.log(`Welcome, ${session.display ?? session.userId}`);
 * });
 * unsubscribe();
 * ```
 */
export function onSignedIn(
  callback: (session: Readonly<ZitadelClientSession>) => void,
): () => void {
  if (!onPage()) {
    return () => {};
  }
  return watchSessionTransition(sessionStore(), "signed-in", (snapshot) => {
    if (snapshot.session) {
      callback(snapshot.session);
    }
  });
}

/**
 * Calls `callback` each time the user signs out while the page is open.
 *
 * It listens to the page's session store, so a sign-out is reported once however it happens: by
 * `signOut()` and the widgets, in another tab of the site, or by a session read that finds nobody
 * where the page showed a user, and by a `signOut({ redirectTo })` that leaves the page. When one user
 * turns straight into another, it runs before `onSignedIn` while the session already shows the new user, so
 * do not sign the new user out in it. It is not called for a page that loads already signed out, nor while
 * the session is `loading` or in `error`.
 *
 * Call it before or after `configureZitadel()`: it starts listening once the project is known. A
 * callback that throws is reported with `console.error` and stops neither the other callbacks nor the
 * store. It does not change what the session store, the hooks or the widgets show.
 *
 * It is a function, not a hook: call it from any code in the browser and keep the returned function to
 * stop listening. On a server, and in a runtime with no `document`, it does nothing and returns a
 * function that does nothing.
 *
 * @param callback - Called once the user is signed out.
 * @returns The function that stops listening.
 *
 * @example
 * ```ts
 * import { onSignedOut } from "@zitadel/sdk-core/session";
 *
 * const unsubscribe = onSignedOut(() => {
 *   window.location.assign("/login");
 * });
 * unsubscribe();
 * ```
 */
export function onSignedOut(callback: () => void): () => void {
  if (!onPage()) {
    return () => {};
  }
  return watchSessionTransition(sessionStore(), "signed-out", () => {
    callback();
  });
}
