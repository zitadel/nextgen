import { isPlatformBrowser } from "@angular/common";
import {
  ApplicationInitStatus,
  computed,
  DestroyRef,
  inject,
  Injectable,
  Injector,
  PLATFORM_ID,
  type Signal,
  signal,
} from "@angular/core";
import {
  awaitsProject,
  type ZitadelBindableStore,
  createResourceBinding,
  type ZitadelResourceRefresh,
} from "@zitadel/sdk-core/session";

/**
 * What the Angular binding returns: each snapshot field as a signal, `refresh`, and the actions of
 * the resource beside them, or none for a resource without actions.
 *
 * @typeParam S - The snapshot of the resource.
 * @typeParam A - The actions of the resource.
 */
export type BoundResource<S, A extends object = object> = {
  readonly [K in keyof S]: Signal<S[K]>;
} & ZitadelResourceRefresh<S> &
  A;

/**
 * Turns a signal of a snapshot into the object a hook returns: one signal per field, `refresh`, and
 * the actions of the resource.
 *
 * @param state - The snapshot to read the fields from.
 * @param fields - The fields of the snapshot.
 * @param refresh - Reads the resource again.
 * @param actions - The actions of the resource, or an empty object.
 * @returns The fields as read-only signals, `refresh`, and the actions.
 */
export function boundResource<S extends object, A extends object>(
  state: Signal<S>,
  fields: readonly (keyof S)[],
  refresh: () => Promise<S>,
  actions: A,
): BoundResource<S, A> {
  const result = { refresh, ...actions } as BoundResource<S, A>;
  for (const key of fields) {
    Object.defineProperty(result, key, {
      enumerable: true,
      value: computed(() => state()[key]),
    });
  }
  return result;
}

/**
 * A store that can say when its answer is settled.
 *
 * @typeParam S - The snapshot of the resource.
 */
interface SettlingStore<S> {
  readonly getSnapshot: () => S;
  readonly subscribe: (listener: () => void) => () => void;
  readonly settled: () => Promise<S>;
}

/**
 * The bindings of environment injectors, one per injector and store.
 *
 * A route guard, a resolver and a root service run in an environment injection context, whose
 * `DestroyRef` outlives the call, for the root injector as long as the application. A binding made
 * per call there would add one more subscription on every navigation. All calls in one injector
 * share a binding instead, which ends when that injector is destroyed.
 */
@Injectable({ providedIn: "root" })
export class SharedResources {
  private readonly bound = new Map<Injector, Map<object, unknown>>();
  private readonly injector = inject(Injector);
  private readonly browser = isPlatformBrowser(inject(PLATFORM_ID));
  private readonly initialized = signal(false);
  private readonly finished: Promise<void>;

  /**
   * Waits for the application's initializers to finish, whether they succeed or not.
   *
   * `ApplicationInitStatus` is asked for in a microtask: it creates the `APP_INITIALIZER` factories
   * while it is constructed, and one of them can be what is injecting this service. A render is no
   * substitute, because a zoneless application runs render hooks while its initializers still wait.
   */
  constructor() {
    const lifetime = { destroyed: false };
    inject(DestroyRef).onDestroy(() => {
      lifetime.destroyed = true;
    });
    this.finished = new Promise<void>((resolve) => {
      queueMicrotask(() => {
        if (lifetime.destroyed) {
          return;
        }
        const finished = (): void => {
          this.initialized.set(true);
          resolve();
        };
        void this.injector.get(ApplicationInitStatus).donePromise.then(finished, finished);
      });
    });
  }

  /**
   * Resolves with a store's newest answer once no read is running.
   *
   * While the application's initializers still run, a `session.no_project` answer is not final: an
   * initializer may be about to call `configureZitadel()`, as it does when the first navigation is
   * blocking and a guard asks. This waits for the store's next answer then, which the store reads
   * by itself once the project is configured. After the initializers have finished, it returns the
   * answer as it is. An initializer that awaits this call is one of the initializers it waits
   * for, so it only gets an answer once another initializer has configured the project.
   *
   * @param store - The store to wait for, such as `sessionStore()`.
   * @returns The newest snapshot of the store.
   */
  async settled<S extends object>(store: SettlingStore<S>): Promise<S> {
    const snapshot = await store.settled();
    if (this.initialized() || !awaitsProject(snapshot)) {
      return snapshot;
    }
    await new Promise<void>((resolve) => {
      const stop = store.subscribe(() => {
        if (!awaitsProject(store.getSnapshot())) {
          resolve();
          queueMicrotask(() => {
            stop();
          });
        }
      });
      void this.finished.then(() => {
        resolve();
        stop();
      });
    });
    return store.settled();
  }

  /**
   * Returns an injector's binding of a store, and makes it on the first call.
   *
   * An environment injector has no render of its own to wait for, so in a browser the binding holds
   * what the store holds, also while a server-rendered page hydrates. A component that must hydrate
   * with the server's `loading` makes its own binding, which waits for that component's render. A
   * server never connects.
   *
   * A binding can be made before an app initializer has called `configureZitadel()`, and the store
   * then answers `session.no_project`, as in every SDK. The store reads again by itself once the
   * project is configured.
   *
   * @param store - The store to bind, such as `sessionStore()`.
   * @param owner - The environment injector that asks. The application's own, if left out.
   * @returns The same binding for the same injector and store.
   */
  bind<S extends object, A extends object>(
    store: ZitadelBindableStore<S, A>,
    owner: Injector = this.injector,
  ): BoundResource<S, A> {
    const bindings = this.bindingsOf(owner);
    const known = bindings.get(store);
    if (known) {
      return known as BoundResource<S, A>;
    }
    const binding = createResourceBinding(store);
    const state = signal<S>(binding.first({ mounted: this.browser }));
    if (this.browser) {
      binding.attach(
        {
          mounted: true,
          afterMount: (start) => {
            start();
          },
          onDispose: (stop) => {
            owner.get(DestroyRef).onDestroy(stop);
          },
        },
        (snapshot) => {
          state.set(snapshot);
        },
      );
    }
    const result = boundResource(state, binding.fields, binding.refresh, binding.actions);
    bindings.set(store, result);
    return result;
  }

  /**
   * Returns the bindings of an injector, and forgets them when that injector is destroyed.
   *
   * @param owner - The environment injector.
   * @returns The injector's bindings, by store.
   */
  private bindingsOf(owner: Injector): Map<object, unknown> {
    const known = this.bound.get(owner);
    if (known) {
      return known;
    }
    const created = new Map<object, unknown>();
    this.bound.set(owner, created);
    owner.get(DestroyRef).onDestroy(() => {
      this.bound.delete(owner);
    });
    return created;
  }
}
