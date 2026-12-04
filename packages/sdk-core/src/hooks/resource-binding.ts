import {
  sessionStore,
  type ZitadelSessionSnapshot,
  type ZitadelUserSnapshot,
} from "./session-store.js";
import { userStore } from "./user-store.js";

/**
 * A store a binding reads: a snapshot, a server snapshot for hydration, subscriptions and a refresh.
 *
 * @typeParam S - The snapshot of the resource.
 * @internal
 */
export interface ZitadelBindableStore<S> {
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
export type ZitadelResourceResult<S> = S & ZitadelResourceRefresh<S>;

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
  [K in ZitadelResourceKind]: () => ZitadelBindableStore<ZitadelResourceSnapshots[K]>;
} = {
  session: sessionStore,
  user: userStore,
};

/**
 * Returns the store of a resource. Every hook binds its store through this table, so a new resource
 * is one entry here and one hook per framework.
 *
 * @param kind - The resource, such as `session`.
 * @returns The resource's store.
 *
 * @internal
 */
export function resourceStore<K extends ZitadelResourceKind>(
  kind: K,
): ZitadelBindableStore<ZitadelResourceSnapshots[K]> {
  return STORES[kind]();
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
export interface ZitadelResourceBinding<S extends object> {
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
  result(snapshot: S): ZitadelResourceResult<S>;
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
export function createResourceBinding<S extends object>(
  store: ZitadelBindableStore<S>,
): ZitadelResourceBinding<S> {
  const initial = store.getServerSnapshot();
  const snapshot = (): S => store.getSnapshot();
  const refresh = (): Promise<S> => store.refresh();
  const connect = (listener: (snapshot: S) => void): (() => void) => {
    return store.subscribe(() => {
      listener(store.getSnapshot());
    });
  };
  return {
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
      return { ...current, refresh };
    },
    refresh,
  };
}
