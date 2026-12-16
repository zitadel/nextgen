import { DOCUMENT, isPlatformBrowser } from "@angular/common";
import {
  ApplicationRef,
  computed,
  DestroyRef,
  inject,
  Injectable,
  PLATFORM_ID,
  type Signal,
  signal,
} from "@angular/core";
import {
  type ZitadelBindableStore,
  createResourceBinding,
  type ZitadelResourceRefresh,
} from "@zitadel/sdk-core/session";

/**
 * What the Angular binding returns: each snapshot field as a signal, and `refresh`.
 */
export type BoundResource<S> = {
  readonly [K in keyof S]: Signal<S[K]>;
} & ZitadelResourceRefresh<S>;

/**
 * Turns a signal of a snapshot into the object a hook returns: one signal per field, and `refresh`.
 *
 * @param state - The snapshot to read the fields from.
 * @param fields - The fields of the snapshot.
 * @param refresh - Reads the resource again.
 * @returns The fields as read-only signals, and `refresh`.
 */
export function boundResource<S extends object>(
  state: Signal<S>,
  fields: readonly (keyof S)[],
  refresh: () => Promise<S>,
): BoundResource<S> {
  const result = { refresh } as BoundResource<S>;
  for (const key of fields) {
    Object.defineProperty(result, key, {
      enumerable: true,
      value: computed(() => state()[key]),
    });
  }
  return result;
}

/**
 * The bindings that live as long as the application, one per store.
 *
 * A route guard, a resolver and a root service run in an environment injection context, whose
 * `DestroyRef` is destroyed only with the application. A binding made per call there would add a
 * subscription that nothing releases, one more on every navigation. All of them share the binding
 * this class holds instead, so a store has at most one such subscription.
 */
@Injectable({ providedIn: "root" })
export class SharedResources {
  private readonly bound = new Map<object, unknown>();
  private readonly destroyRef = inject(DestroyRef);
  private readonly appRef = inject(ApplicationRef);
  private readonly browser = isPlatformBrowser(inject(PLATFORM_ID));
  private readonly document = inject(DOCUMENT);

  /**
   * Returns the application's binding of a store, and makes it on the first call.
   *
   * A client-rendered application connects at once, so a signal read after `settled()` holds the
   * answer. A server-rendered document connects once the application is stable, so the hydrating
   * render shows `loading` as the server's markup does. A server never connects.
   *
   * @param store - The store to bind, such as `sessionStore()`.
   * @returns The same binding for the same store.
   */
  bind<S extends object>(store: ZitadelBindableStore<S>): BoundResource<S> {
    const known = this.bound.get(store);
    if (known) {
      return known as BoundResource<S>;
    }
    const binding = createResourceBinding(store);
    const state = signal<S>(binding.initial);
    if (this.browser) {
      const hydrating = this.document.querySelector("[ng-server-context]") !== null;
      let start = (): void => {};
      binding.attach(
        {
          mounted: !hydrating,
          afterMount: (connect) => {
            start = connect;
          },
          onDispose: (stop) => {
            this.destroyRef.onDestroy(stop);
          },
        },
        (snapshot) => {
          state.set(snapshot);
        },
      );
      if (hydrating) {
        void this.appRef.whenStable().then(() => {
          start();
        });
      }
    }
    const result = boundResource(state.asReadonly(), binding.fields, binding.refresh);
    this.bound.set(store, result);
    return result;
  }
}
