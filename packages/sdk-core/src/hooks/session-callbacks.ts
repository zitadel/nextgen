import { getZitadelConfig, ZITADEL_SESSION_CHANGED_EVENT } from "../config.js";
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
  readonly out: Set<(snapshot: ZitadelSessionSnapshot) => void>;
  readonly in: Set<(snapshot: ZitadelSessionSnapshot) => void>;
  stop: (() => void) | null;
  gate: ReturnType<typeof sessionGate>;
  userId: string | null;
  /**
   * The user whose sign-out `zitadel-signout` announced while the store still shows them.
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
 * Whether a `zitadel-signout` event ends the session of the watched project: it fires on the page itself,
 * or on a widget that is bound to no other project than the one the page is configured with.
 *
 * @param target - Where the event was fired.
 * @param page - The page's event target.
 * @param projectId - The project the page is configured with, if known.
 * @returns `true` when the sign-out is the watched project's own.
 */
function ownsSignOut(
  target: EventTarget | null,
  page: EventTarget,
  projectId: string | undefined,
): boolean {
  if (target === page) {
    return true;
  }
  if (!(target instanceof Element)) {
    return false;
  }
  const bound: unknown = Reflect.get(target, "project");
  const named =
    typeof bound === "object" && bound !== null && "projectId" in bound
      ? bound.projectId
      : target.getAttribute("project-id");
  return typeof named !== "string" || named === "" || named === projectId;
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
 * The first settled answer only sets the starting point, so a page that loads signed in or signed
 * out calls nothing. A change from one user straight to another counts as a sign-out followed by a
 * sign-in: every signed-out callback runs first, while the snapshot already shows the new user, and then
 * every signed-in callback. A sign-out that this page starts and that then leaves the page, such as
 * `signOut({ redirectTo })`, is reported when `zitadel-signout` fires on `events` or on a widget of the page's own project,
 * so a widget bound to another project cannot trigger it. A first answer that follows a finished sign-in flow
 * counts as a sign-in when no answer was known before, such as after a failed first read. The leaving
 * sign-out is reported because the store keeps
 * showing the user until the page is gone. `loading` and `error` snapshots change nothing, and a failed
 * refresh keeps the last answer, so none of them calls anything either. A callback that throws is
 * reported with `console.error` and stops neither the other callbacks nor the store.
 *
 * @param store - The session store to watch.
 * @param transition - The change to listen for.
 * @param callback - Called with the snapshot that shows the change.
 * @param events - Where `zitadel-signout` arrives; the page's `document` unless a test passes its own.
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
  projectId: () => string | undefined = () => getZitadelConfig()?.projectId,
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
    const leaving = (event: Event): void => {
      if (mine.gate !== "signed-in" || !ownsSignOut(event.target, events, projectId())) {
        return;
      }
      mine.ended = mine.userId;
      mine.gate = "signed-out";
      mine.userId = null;
      callAll(mine.out, store.getSnapshot(), "onSignedOut");
    };
    const completing = (): void => {
      mine.completed = mine.gate === null;
      mine.ended = null;
    };
    const changed = (): void => {
      mine.ended = null;
    };
    events.addEventListener("zitadel-signout", leaving);
    events.addEventListener("zitadel-flow-complete", completing);
    events.addEventListener(ZITADEL_SESSION_CHANGED_EVENT, changed);
    const unsubscribe = store.subscribe((snapshot) => {
      const gate = sessionGate(snapshot);
      if (gate === null) {
        return;
      }
      const before = mine.gate;
      const userId = snapshot.session?.userId ?? null;
      if (mine.ended !== null && gate === "signed-in" && userId === mine.ended) {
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
      events.removeEventListener("zitadel-signout", leaving);
      events.removeEventListener("zitadel-flow-complete", completing);
      events.removeEventListener(ZITADEL_SESSION_CHANGED_EVENT, changed);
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
 * It listens to the page's session store, so a sign-in is reported once however it happens: by
 * `signIn()` and the widgets, in another tab of the site, or by a session read that finds a user the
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
