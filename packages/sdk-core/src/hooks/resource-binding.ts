import {
  sessionStore,
  type ZitadelSessionSnapshot,
  type ZitadelUserSnapshot,
} from "./session-store.js";
import { userStore } from "./user-store.js";
import {
  accessTokenActions,
  consentActions,
  passkeyActions,
  profileActions,
  sessionActions,
  type ZitadelPasskeyActions,
  type ZitadelProfileActions,
  type ZitadelRemoveAction,
  type ZitadelSessionActions,
} from "../resources/actions.js";
import { selfStores } from "../resources/me.js";

/**
 * The snapshot a self-data store holds.
 */
type SelfSnapshot<F extends (...args: never[]) => { getSnapshot: () => unknown }> = ReturnType<
  ReturnType<F>["getSnapshot"]
>;

/**
 * The options a self-data read takes.
 */
type SelfOptions<F extends (...args: never[]) => unknown> = Parameters<F>[0];

/**
 * A store a binding reads: a snapshot, a server snapshot for hydration, subscriptions and a refresh.
 *
 * @typeParam S - The snapshot of the resource.
 * @internal
 */
export interface ZitadelBindableStore<S, A extends object = object> {
  /**
   * The actions that change what the store reads, or none. Each one refreshes the stores of its
   * kind when it succeeds.
   */
  readonly actions?: A;
  /**
   * Returns the current snapshot. It returns the same object until the snapshot changes.
   */
  getSnapshot: () => S;
  /**
   * Returns the snapshot to render on a server and to hydrate from.
   */
  getServerSnapshot: () => S;
  /**
   * Listens for snapshot changes and returns the function that stops listening.
   *
   * @param listener - Called after each change.
   */
  subscribe: (listener: () => void) => () => void;
  /**
   * Reads the resource again and resolves with the newest snapshot. It never rejects.
   */
  refresh: () => Promise<S>;
}

/**
 * The part of every resource hook's result that reads the resource again. Every framework returns
 * it as it is, beside the snapshot's fields.
 *
 * @typeParam S - The snapshot of the resource, such as {@link ZitadelSessionSnapshot}.
 */
export interface ZitadelResourceRefresh<S> {
  /**
   * Reads the resource again and updates every component that uses the hook.
   *
   * Call it after your code changes the session, for example from a sign-out handler, to update
   * every component that uses the hook without a page load. It resolves with the snapshot of the
   * newest read, which can be a read that started after this call, and it never rejects. A failed
   * read resolves with a snapshot whose `error` is set, and the earlier answer stays visible.
   *
   * @returns The snapshot of the newest read.
   */
  readonly refresh: () => Promise<S>;
}

/**
 * What a resource hook returns, before a framework wraps its fields: the snapshot, and a way to read
 * it again.
 *
 * React, Solid, Svelte and Qwik return this shape as it is. Vue and Angular wrap each snapshot field
 * in a ref or a signal and keep {@link ZitadelResourceRefresh} as it is.
 *
 * @typeParam S - The snapshot of the resource, such as {@link ZitadelSessionSnapshot}.
 */
export type ZitadelResourceResult<S, A extends object = object> = S & ZitadelResourceRefresh<S> & A;

/**
 * The actions of each resource that has any, by resource name: the one-word writes a hook returns
 * beside `refresh`. A resource that is not here has none.
 */
export interface ZitadelResourceActions {
  /**
   * `update(fields)` on `useMyProfile()`.
   */
  myProfile: ZitadelProfileActions;
  /**
   * `signOut(id)` on `useMySessions()`.
   */
  mySessions: ZitadelSessionActions;
  /**
   * `add()`, `rename(id, name)` and `remove(id)` on `useMyPasskeys()`.
   */
  myPasskeys: ZitadelPasskeyActions;
  /**
   * `remove(id)` on `useMyConsents()`.
   */
  myConsents: ZitadelRemoveAction;
  /**
   * `remove(id)` on `useMyAccessTokens()`.
   */
  myAccessTokens: ZitadelRemoveAction;
}

/**
 * The actions a resource's hook returns beside `refresh`, or nothing for a resource with none.
 */
export type ZitadelActionsOf<K extends string> = K extends keyof ZitadelResourceActions
  ? ZitadelResourceActions[K]
  : object;

/**
 * The resources a hook can bind, by name, and the snapshot of each.
 *
 * @internal
 */
export interface ZitadelResourceSnapshots {
  /**
   * The page's session.
   */
  session: ZitadelSessionSnapshot;
  /**
   * The user view of the page's session.
   */
  user: ZitadelUserSnapshot;
  /**
   * The signed-in user's own profile.
   */
  myProfile: SelfSnapshot<typeof selfStores.getMyUser>;
  /**
   * The user schema that applies to the signed-in user.
   */
  myUserSchema: SelfSnapshot<typeof selfStores.getMyUserSchema>;
  /**
   * The details of the signed-in user's current session.
   */
  mySessionDetails: SelfSnapshot<typeof selfStores.getMySession>;
  /**
   * The signed-in user's sessions.
   */
  mySessions: SelfSnapshot<typeof selfStores.listMySessions>;
  /**
   * The signed-in user's passkeys.
   */
  myPasskeys: SelfSnapshot<typeof selfStores.listMyPasskeys>;
  /**
   * The identity provider accounts linked to the signed-in user.
   */
  myIdentityLinks: SelfSnapshot<typeof selfStores.listMyIdentityLinks>;
  /**
   * The consents the signed-in user has granted.
   */
  myConsents: SelfSnapshot<typeof selfStores.listMyConsents>;
  /**
   * Whether the signed-in user has a password, and its state.
   */
  myPasswordState: SelfSnapshot<typeof selfStores.getMyPasswordState>;
  /**
   * The signed-in user's personal access tokens.
   */
  myAccessTokens: SelfSnapshot<typeof selfStores.listMyPersonalAccessTokens>;
  /**
   * The teams the signed-in user belongs to.
   */
  myTeams: SelfSnapshot<typeof selfStores.listMyTeams>;
}

/**
 * The options each resource hook takes, by resource name. Every `useMy<Resource>` hook (and
 * `injectMy<Resource>` in Angular) takes the entry of its resource as its one optional argument,
 * and `getMe()` takes the same options for the server read of the same name.
 *
 * The options are the query parameters of the API read, such as `limit` and `page_token` for a
 * list. Leave them out to read with the server's defaults. The hooks of the session and the user
 * take no options, so their entries are `undefined`.
 *
 * Hooks with the same options share one read: the order of the keys does not matter, and a key set
 * to `undefined` counts as left out. A `project_id` that is left out, `undefined` or `null` takes
 * the configured project, and the server refuses a project that is not the signed-in session's.
 *
 * @example
 * ```ts
 * import type { ZitadelResourceOptions } from "@zitadel/sdk-core/session";
 *
 * const firstPage: ZitadelResourceOptions["mySessions"] = { limit: 20 };
 * ```
 */
export interface ZitadelResourceOptions {
  /**
   * The session takes no options.
   */
  session: undefined;
  /**
   * The user takes no options.
   */
  user: undefined;
  /**
   * The options of the read of the signed-in user's own profile.
   */
  myProfile: SelfOptions<typeof selfStores.getMyUser>;
  /**
   * The options of the read of the user schema that applies to the signed-in user.
   */
  myUserSchema: SelfOptions<typeof selfStores.getMyUserSchema>;
  /**
   * The options of the read of the details of the signed-in user's current session.
   */
  mySessionDetails: SelfOptions<typeof selfStores.getMySession>;
  /**
   * The options of the read of the signed-in user's sessions.
   */
  mySessions: SelfOptions<typeof selfStores.listMySessions>;
  /**
   * The options of the read of the signed-in user's passkeys.
   */
  myPasskeys: SelfOptions<typeof selfStores.listMyPasskeys>;
  /**
   * The options of the read of the identity provider accounts linked to the signed-in user.
   */
  myIdentityLinks: SelfOptions<typeof selfStores.listMyIdentityLinks>;
  /**
   * The options of the read of the consents the signed-in user has granted.
   */
  myConsents: SelfOptions<typeof selfStores.listMyConsents>;
  /**
   * The options of the read of whether the signed-in user has a password, and its state.
   */
  myPasswordState: SelfOptions<typeof selfStores.getMyPasswordState>;
  /**
   * The options of the read of the signed-in user's personal access tokens.
   */
  myAccessTokens: SelfOptions<typeof selfStores.listMyPersonalAccessTokens>;
  /**
   * The options of the read of the teams the signed-in user belongs to.
   */
  myTeams: SelfOptions<typeof selfStores.listMyTeams>;
}

/**
 * The name of a resource a hook can bind.
 *
 * @internal
 */
export type ZitadelResourceKind = keyof ZitadelResourceSnapshots;

/**
 * The store of each resource. A framework that can pass only serializable values, as Qwik's QRLs
 * can, names a resource by kind and looks its store up here.
 */
const STORES: {
  [K in ZitadelResourceKind]: (
    options?: ZitadelResourceOptions[K],
  ) => ZitadelBindableStore<ZitadelResourceSnapshots[K]>;
} = {
  session: sessionStore,
  user: userStore,
  myProfile: selfStores.getMyUser,
  myUserSchema: selfStores.getMyUserSchema,
  mySessionDetails: selfStores.getMySession,
  mySessions: selfStores.listMySessions,
  myPasskeys: selfStores.listMyPasskeys,
  myIdentityLinks: selfStores.listMyIdentityLinks,
  myConsents: selfStores.listMyConsents,
  myPasswordState: selfStores.getMyPasswordState,
  myAccessTokens: selfStores.listMyPersonalAccessTokens,
  myTeams: selfStores.listMyTeams,
};

/**
 * The actions of each resource that has any. The actions hold no state: each one finds the live
 * stores of its kind when it runs.
 */
const ACTIONS = {
  myProfile: profileActions(),
  mySessions: sessionActions(),
  myPasskeys: passkeyActions(),
  myConsents: consentActions(),
  myAccessTokens: accessTokenActions(),
} satisfies { [K in keyof ZitadelResourceActions]: ZitadelResourceActions[K] };

/**
 * The store that carries its actions, by the store it wraps, so a store keeps one identity across
 * calls and a binding that memoizes on it does not reconnect on every render.
 */
const withActions = new WeakMap<object, object>();

/**
 * Returns the store of a resource. Every hook binds its store through this table, so a new resource
 * is one entry here and one hook per framework.
 *
 * @param kind - The resource, such as `session` or `myProfile`.
 * @param options - The options of the read, for a resource that takes them.
 * @returns The resource's store. The same name and options return the same store.
 *
 * @internal
 */
export function resourceStore<K extends ZitadelResourceKind>(
  kind: K,
  options?: ZitadelResourceOptions[K],
): ZitadelBindableStore<ZitadelResourceSnapshots[K], ZitadelActionsOf<K>> {
  const store = STORES[kind](options) as ZitadelBindableStore<ZitadelResourceSnapshots[K]>;
  const actions = ACTIONS[kind as keyof typeof ACTIONS] as ZitadelActionsOf<K> | undefined;
  if (!actions) {
    return store as ZitadelBindableStore<ZitadelResourceSnapshots[K], ZitadelActionsOf<K>>;
  }
  const known = withActions.get(store);
  if (known) {
    return known as ZitadelBindableStore<ZitadelResourceSnapshots[K], ZitadelActionsOf<K>>;
  }
  const bound: ZitadelBindableStore<ZitadelResourceSnapshots[K], ZitadelActionsOf<K>> = {
    getSnapshot: () => store.getSnapshot(),
    getServerSnapshot: () => store.getServerSnapshot(),
    subscribe: (listener) => store.subscribe(listener),
    refresh: () => store.refresh(),
    actions,
  };
  withActions.set(store, bound);
  return bound;
}

/**
 * The framework's component lifecycle, as a binding sees it. Each framework describes its own
 * lifecycle in these three members, and sdk-core decides from them when a binding connects.
 *
 * @internal
 */
export interface ZitadelHookLifecycle {
  /**
   * Whether the component has already mounted, or there is no component to wait for. A hook called
   * after the mount, or outside a component, shows the store's answer at once, because its framework
   * never runs a mount callback registered that late.
   */
  readonly mounted: boolean;
  /**
   * Runs the callback once the component is mounted.
   *
   * @param start - The callback that connects the binding.
   */
  afterMount(start: () => void): void;
  /**
   * Runs the callback when the component goes.
   *
   * @param stop - The callback that disconnects the binding.
   */
  onDispose(stop: () => void): void;
}

/**
 * The lifecycle every framework binding shares, so each binding is only glue around it.
 *
 * A framework binding describes its lifecycle as a {@link ZitadelHookLifecycle}, asks the binding
 * for the first value to render, attaches the binding to the lifecycle, and returns `result` of the
 * snapshot. A store has one answer for the page, so there is nothing to look up.
 *
 * @typeParam S - The snapshot of the resource.
 * @internal
 */
export interface ZitadelResourceBinding<S extends object, A extends object = object> {
  /**
   * The actions of the resource, or an empty object.
   */
  readonly actions: A;
  /**
   * The snapshot a server renders and a hydration starts from.
   */
  readonly initial: S;
  /**
   * The fields of the snapshot, the ones a framework makes reactive one by one.
   */
  readonly fields: readonly (keyof S)[];
  /**
   * Returns the store's current snapshot.
   *
   * @returns The current snapshot.
   */
  snapshot(): S;
  /**
   * Returns the value a binding shows before it is connected. Before the component mounts it is the
   * server's snapshot, so a hydrating render matches the server's markup. Once the component has
   * mounted, or outside a component, nothing hydrates, so it is the store's current answer.
   *
   * @param lifecycle - Whether the component has mounted.
   * @returns The snapshot to show first.
   */
  first(lifecycle: Pick<ZitadelHookLifecycle, "mounted">): S;
  /**
   * Subscribes the listener to the store's changes and returns the function that unsubscribes. The
   * listener is called at once with the current snapshot, then after each change.
   *
   * @param listener - Called with the current snapshot, then with the snapshot after each change.
   * @returns The function that disconnects.
   */
  connect(listener: (snapshot: S) => void): () => void;
  /**
   * Connects `update` to the store for as long as the component lives. It connects at once when the
   * component has mounted, and otherwise once it mounts. It disconnects when the component goes, and
   * a component that goes before it mounts never connects.
   *
   * @param lifecycle - The framework's lifecycle.
   * @param update - Called with the current snapshot on connect, and with each change after.
   */
  attach(lifecycle: ZitadelHookLifecycle, update: (snapshot: S) => void): void;
  /**
   * Returns what the hook hands to the app for a snapshot: the snapshot and `refresh`.
   *
   * @param snapshot - The snapshot to show.
   * @returns The snapshot with `refresh`.
   */
  result(snapshot: S): ZitadelResourceResult<S, A>;
  /**
   * Reads the resource again and resolves with the newest snapshot.
   *
   * @returns The snapshot of the newest read.
   */
  refresh(): Promise<S>;
}

/**
 * Creates the binding of one store.
 *
 * @param store - The store, such as `sessionStore()`.
 * @returns The binding.
 * @internal
 */
export function createResourceBinding<S extends object, A extends object = object>(
  store: ZitadelBindableStore<S, A>,
): ZitadelResourceBinding<S, A> {
  const actions = (store.actions ?? {}) as A;
  const initial = store.getServerSnapshot();
  const snapshot = (): S => store.getSnapshot();
  const refresh = (): Promise<S> => store.refresh();
  const connect = (listener: (snapshot: S) => void): (() => void) => {
    return store.subscribe(() => {
      listener(store.getSnapshot());
    });
  };
  return {
    actions,
    initial,
    fields: Object.keys(initial) as (keyof S)[],
    snapshot,
    first: (lifecycle) => {
      if (lifecycle.mounted) {
        return snapshot();
      }
      return initial;
    },
    connect,
    attach: (lifecycle, update) => {
      // Once stopped, the connection never starts, so a mount that comes after the component went
      // connects nothing.
      const link: { disconnect?: () => void; stopped: boolean } = { stopped: false };
      const start = (): void => {
        if (link.stopped || link.disconnect) {
          return;
        }
        link.disconnect = connect(update);
        update(snapshot());
      };
      const stop = (): void => {
        link.stopped = true;
        link.disconnect?.();
        link.disconnect = undefined;
      };
      if (lifecycle.mounted) {
        start();
      } else {
        lifecycle.afterMount(start);
      }
      lifecycle.onDispose(stop);
    },
    result: (current) => {
      return { ...current, refresh, ...actions };
    },
    refresh,
  };
}
