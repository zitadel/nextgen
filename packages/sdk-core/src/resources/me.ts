import { HttpUnauthorizedError } from "@zitadel/api/runtime/fetch";

import { getApi, getZitadelConfig, type ZitadelApi, type ZitadelProject } from "../config.js";
import {
  createStore,
  loadingStore,
  onPage,
  type ZitadelStore,
  type ZitadelStoreDefinition,
  type ZitadelStoreFailure,
} from "../hooks/store.js";
import { sessionStore, type ZitadelSessionSnapshot } from "../hooks/session-store.js";
import { selfReadArguments, type ZitadelSelfReadOptions } from "./self-reads.js";

/**
 * Where an account read stands: `loading` until the first answer, `ready` once it has data, and
 * `error` when the last read failed.
 */
export type ZitadelResourceStatus = "loading" | "ready" | "error";

/**
 * What an account read holds at one moment.
 *
 * @typeParam T - The data the read returns.
 */
export interface ZitadelResourceSnapshot<T> {
  /**
   * Where the read stands.
   */
  readonly status: ZitadelResourceStatus;
  /**
   * The newest answer, or `null` before the first one. A failed read keeps the last answer, except
   * when the server answers that nobody is signed in. It is frozen, nested objects and arrays
   * included, so no caller can change what another one reads.
   */
  readonly data: T | null;
  /**
   * The error of the last failed read, or `null`.
   */
  readonly error: unknown;
}

/**
 * The operation names of the API that the caller's own session may read, with a store for each.
 * Every name here is a `GET` operation that `GET /users/me` or `GET /sessions/me` scope to the caller.
 */
export const selfReadOperations = [
  "getMyUser",
  "getMyUserSchema",
  "getMySession",
  "listMySessions",
  "listMyPasskeys",
  "listMyIdentityLinks",
  "listMyConsents",
  "getMyPasswordState",
  "listMyPersonalAccessTokens",
  "listMyTeams",
] as const;

/**
 * The self-scoped operations that change data and are exposed as an action of a hook. The `revoke`
 * operation that ends another session is `revokeSession`, which is not self-scoped by its path.
 */
export const selfWriteOperations = [
  "updateMyUser",
  "updateMyPasskey",
  "deleteMyPasskey",
  "revokeMyConsent",
  "revokeMyPersonalAccessToken",
  "createMyPasskeyRegistration",
  "completeMyPasskeyRegistration",
] as const;

/**
 * The self-scoped operations that change data and no hook exposes yet, each with the reason.
 */
export const pendingWriteOperations = [
  "revokeMySession",
  "revokeMyConsents",
  "createMyPersonalAccessToken",
] as const;

/**
 * The self-scoped reads that are not exposed as a store, each with the reason.
 */
export const excludedOperations: Readonly<Record<string, string>> = {
  getMySessionCsrfToken: "Returns a request token, not data to render.",
  listMyProjects:
    "Answers a platform account, the console's and the CLI's: an app's session belongs to its own project and is refused.",
};

/**
 * The name of a self-scoped read.
 */
type SelfRead = (typeof selfReadOperations)[number] & keyof ZitadelApi;

/**
 * The client function of a self-scoped read.
 */
type Operation<K extends SelfRead> = Extract<ZitadelApi[K], (...args: never[]) => unknown>;

/**
 * The options a self-scoped read takes.
 */
type Params<K extends SelfRead> = ZitadelSelfReadOptions[K];

/**
 * The data a self-scoped read answers with.
 */
type Data<K extends SelfRead> = Awaited<ReturnType<Operation<K>>>;

/**
 * The error a self-scoped read reports when `configureZitadel()` has not run on the page.
 */
class MissingConfigurationError extends Error {
  /**
   * Builds the error with the message every unconfigured read reports.
   */
  constructor() {
    super("configureZitadel() has not run on this page.");
    this.name = "MissingConfigurationError";
  }
}

/**
 * The request options of every self-scoped read and write. The session cookie is sent even when `proxyPath`
 * is an absolute URL on another origin.
 */
export const SELF_READ_INIT: RequestInit = { credentials: "include" };

/**
 * The snapshot of every account read before any answer, which is also what a server renders.
 */
const loading: ZitadelResourceSnapshot<never> = Object.freeze({
  status: "loading",
  data: null,
  error: null,
});

/**
 * Whether a failed read means nobody is signed in. A store then drops its answer, so the previous
 * person's data does not stay on the page after a sign-out.
 *
 * @param error - The error the read rejected with.
 * @returns `true` when the server answered 401.
 */
function signedOut(error: unknown): boolean {
  return error instanceof HttpUnauthorizedError;
}

/**
 * Builds the snapshot of a failed account read. It keeps the last data, unless the server answered
 * that nobody is signed in.
 *
 * @typeParam T - The data the read returns.
 * @param previous - The snapshot the store holds.
 * @param failure - Why the read gave no answer.
 * @returns The snapshot to publish.
 */
function failedRead<T>(
  previous: ZitadelResourceSnapshot<T>,
  failure: ZitadelStoreFailure,
): ZitadelResourceSnapshot<T> {
  if (failure.reason === "no_project") {
    return { status: "error", data: previous.data, error: new MissingConfigurationError() };
  }
  return {
    status: "error",
    data: signedOut(failure.error) ? null : previous.data,
    error: failure.error,
  };
}

/**
 * Serializes options with their object keys sorted, so `{ a, b }` and `{ b, a }` share one store.
 *
 * @param options - The options of the read, or `undefined` for none.
 * @returns The key that identifies the store for these options.
 */
function stableKey(options: unknown): string {
  return JSON.stringify(options ?? null, (_key, value: unknown) => {
    if (value === null || typeof value !== "object" || Array.isArray(value)) {
      return value;
    }
    return Object.fromEntries(
      Object.keys(value)
        .sort()
        .map((name) => [name, (value as Record<string, unknown>)[name]]),
    );
  });
}

/**
 * Freezes an answer and every object and array inside it, so a caller that changes the data it
 * reads throws in strict code and changes nothing otherwise. The answers are parsed JSON, so they
 * hold no cycles; an object already frozen was frozen here whole and is skipped.
 *
 * @param value - The answer, or a value inside it.
 */
function deepFreeze(value: unknown): void {
  if (value === null || typeof value !== "object" || Object.isFrozen(value)) {
    return;
  }
  Object.freeze(value);
  for (const child of Object.values(value)) {
    deepFreeze(child);
  }
}

/**
 * Calls one operation of the project's API, filling `project_id` when the operation takes it.
 *
 * A `project_id` the caller passes is sent as given. One the caller leaves out, `undefined` or
 * `null` takes the configured project, so a read never goes out without one. The server rejects a
 * project that is not the signed-in session's, so a caller cannot read another project through
 * these stores.
 *
 * @param op - The operation name.
 * @param project - The configured project.
 * @param options - The options of the read, as the store copied them.
 * @returns The operation's answer.
 * @throws {Error} When the API client has no such operation.
 */
async function callOperation(
  op: SelfRead,
  project: ZitadelProject,
  options: Readonly<Record<string, unknown>> | undefined,
): Promise<unknown> {
  const api = getApi(project) as unknown as Record<
    string,
    ((...args: unknown[]) => Promise<unknown>) | undefined
  >;
  const call = api[op];
  if (!call) {
    throw new Error(`Unknown operation: ${op}`);
  }
  return call(...selfReadArguments(op, options, project.projectId), SELF_READ_INIT);
}

/**
 * The account store of any kind, as the session follower refreshes it.
 */
type AnyAccountStore = ZitadelStore<ZitadelResourceSnapshot<unknown>>;

/**
 * Every account store of the page, of every kind, that has not been released: the stores the
 * session follower refreshes when the signed-in user changes.
 */
const accountStores = new Set<AnyAccountStore>();

/**
 * Whether the page's account stores follow the page's session store yet. They start following when
 * the first account store is built in a browser.
 */
const following: { started: boolean } = { started: false };

/**
 * The signed-in user of a settled session answer: the user id when signed in, `null` when signed
 * out, and `undefined` while the session is `loading` or has failed with no earlier answer.
 *
 * @param snapshot - The session snapshot.
 * @returns The user id, `null`, or `undefined` when the answer says nothing about the user.
 */
function settledUser(snapshot: ZitadelSessionSnapshot): string | null | undefined {
  if (snapshot.status === "authenticated") {
    return snapshot.session?.userId ?? null;
  }
  if (snapshot.status === "unauthenticated") {
    return null;
  }
  return undefined;
}

/**
 * Makes account stores follow the signed-in user of a session store. When a settled answer names
 * another user than the previous settled answer, signed out to signed in, signed in to signed out,
 * or one user to another, every store that `stores` returns reads again. When the session's first
 * settled answer is signed out, the stores that hold data read again. Otherwise the first answer
 * only records the user, because an account store already reads on its own first subscribe,
 * and an answer that changes only `isRefreshing` or the error names the same user and reads nothing.
 *
 * @param session - The session store to follow.
 * @param stores - Returns the account stores to read again.
 * @returns The function that stops following.
 *
 * @internal
 */
export function followSession(
  session: Pick<ZitadelStore<ZitadelSessionSnapshot>, "subscribe">,
  stores: () => Iterable<Pick<AnyAccountStore, "getSnapshot" | "refresh">>,
): () => void {
  const seen: { user: string | null | undefined } = { user: undefined };
  return session.subscribe((snapshot) => {
    const user = settledUser(snapshot);
    if (user === undefined) {
      return;
    }
    const previous = seen.user;
    seen.user = user;
    if (previous === user || (previous === undefined && user !== null)) {
      return;
    }
    for (const store of stores()) {
      // With no earlier answer to compare to, only a signed-out answer says something: data that a
      // store already holds belongs to somebody who is no longer signed in.
      if (previous !== undefined || (user === null && store.getSnapshot().data !== null)) {
        void store.refresh();
      }
    }
  });
}

/**
 * Makes the page's account stores follow the page's session store, once per page.
 */
function followSessionStore(): void {
  if (following.started) {
    return;
  }
  following.started = true;
  followSession(sessionStore(), () => {
    return [...accountStores];
  });
}

/**
 * The live stores of every self-scoped read, by operation name and options key: what an action
 * reads again after it changes the data of that kind.
 */
const liveStores = new Map<string, Map<string, AnyAccountStore>>();

/**
 * Reads again every live store of the given self-scoped reads, whatever options each was built
 * with, and waits for all of them. It never rejects, because a store's refresh does not.
 *
 * @param operations - The names of the reads whose stores to read again.
 * @returns Once every store has its new answer.
 *
 * @internal
 */
export async function refreshSelfStores(
  operations: readonly (typeof selfReadOperations)[number][],
): Promise<void> {
  const pending: Promise<unknown>[] = [];
  for (const operation of operations) {
    for (const store of liveStores.get(operation)?.values() ?? []) {
      pending.push(store.refresh());
    }
  }
  await Promise.all(pending);
}

/**
 * The function that returns the shared store of one account read for a set of options.
 *
 * @typeParam P - The options of the read.
 * @typeParam T - The data the read returns.
 */
type AccountStores<P, T> = (options?: P) => ZitadelStore<ZitadelResourceSnapshot<T>>;

/**
 * Builds the store function of one self-scoped read: one store per set of options, shared by every
 * caller with the same options, built on the same engine as the session store.
 *
 * A store copies the options it is built with, and every read sends that copy, so a caller that
 * changes its object afterwards changes nothing. The options are flat query values, so a shallow
 * copy is a full one. An option set to `undefined` is left out of the copy, so no options, `{}` and
 * `{ limit: undefined }` share one store and one read. Each answer's data is deep-frozen before it
 * is published, as the session store freezes its session, so no caller can change what another
 * reads. On a server it builds nothing and keeps nothing: every call returns one store
 * that stays `loading`, so distinct options do not fill a cache for the life of the process.
 *
 * A store does not read on `zitadel-signout` or `zitadel-session-changed` itself: every account
 * store reads again when the page's session store answers with another signed-in user, so an
 * in-place sign-in and a sign-out both reach it. A store is released once nothing has subscribed to
 * it for nanostores' unmount delay: it leaves the map and stops hearing the page's events, so the
 * next caller with the same options gets a new store that reads again.
 *
 * @param op - The operation name.
 * @returns The function that returns the shared store for a set of options.
 */
function selfResource<K extends SelfRead>(op: K): AccountStores<Params<K>, Data<K>> {
  const stores = new Map<string, ZitadelStore<ZitadelResourceSnapshot<Data<K>>>>();
  liveStores.set(op, stores as unknown as Map<string, AnyAccountStore>);
  const server = loadingStore<ZitadelResourceSnapshot<Data<K>>>(loading);
  return (options) => {
    if (!onPage()) {
      return server;
    }
    const given = Object.entries((options ?? {}) as Record<string, unknown>).filter(([, value]) => {
      return value !== undefined;
    });
    const copy: Readonly<Record<string, unknown>> | undefined =
      given.length > 0 ? Object.fromEntries(given) : undefined;
    const key = stableKey(copy);
    const known = stores.get(key);
    if (known) {
      return known;
    }
    followSessionStore();
    const definition: ZitadelStoreDefinition<ZitadelResourceSnapshot<Data<K>>> = {
      loading,
      read: async (project) => {
        const data = (await callOperation(op, project, copy)) as Data<K>;
        return { status: "ready", data, error: null };
      },
      failed: failedRead,
      published: (_previous, next) => {
        deepFreeze(next.data);
        return next;
      },
      mounted: () => {
        // A store released while a caller kept it comes back on that caller's next subscribe.
        if (!stores.has(key)) {
          stores.set(key, store);
        }
        accountStores.add(store);
        return () => {
          if (stores.get(key) === store) {
            stores.delete(key);
          }
          accountStores.delete(store);
        };
      },
    };
    const store = createStore(definition, { config: getZitadelConfig, events: document });
    stores.set(key, store);
    accountStores.add(store);
    return store;
  };
}

/**
 * The store function of each self-scoped read, keyed by operation name.
 */
export const selfStores = {
  /**
   * The signed-in user's own profile. Returns the shared store for the given options.
   */
  getMyUser: selfResource("getMyUser"),
  /**
   * The user schema that applies to the signed-in user. Returns the shared store for the given options.
   */
  getMyUserSchema: selfResource("getMyUserSchema"),
  /**
   * The details of the signed-in user's current session. Returns the shared store for the given options.
   */
  getMySession: selfResource("getMySession"),
  /**
   * The signed-in user's sessions. Returns the shared store for the given options.
   */
  listMySessions: selfResource("listMySessions"),
  /**
   * The signed-in user's passkeys. Returns the shared store for the given options.
   */
  listMyPasskeys: selfResource("listMyPasskeys"),
  /**
   * The identity provider accounts linked to the signed-in user. Returns the shared store for the given options.
   */
  listMyIdentityLinks: selfResource("listMyIdentityLinks"),
  /**
   * The consents the signed-in user has granted. Returns the shared store for the given options.
   */
  listMyConsents: selfResource("listMyConsents"),
  /**
   * Whether the signed-in user has a password, and its state. Returns the shared store for the given options.
   */
  getMyPasswordState: selfResource("getMyPasswordState"),
  /**
   * The signed-in user's personal access tokens. Returns the shared store for the given options.
   */
  listMyPersonalAccessTokens: selfResource("listMyPersonalAccessTokens"),
  /**
   * The teams the signed-in user belongs to. Returns the shared store for the given options.
   */
  listMyTeams: selfResource("listMyTeams"),
} satisfies Record<SelfRead, unknown>;
