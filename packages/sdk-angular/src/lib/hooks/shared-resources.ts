import { DOCUMENT, isPlatformBrowser } from "@angular/common";
import {
  afterNextRender,
  ApplicationRef,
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
  private readonly document = inject(DOCUMENT);
  private readonly application = inject(ApplicationRef);

  /**
   * Returns an injector's binding of a store, and makes it on the first call.
   *
   * A client-rendered application connects at once, so a signal read after `settled()` holds the
   * answer. While a server-rendered application hydrates, which is until its root component is
   * bootstrapped, a binding connects after the next render, so the hydrating render shows `loading`
   * as the server's markup does. A binding made later connects at once: Angular keeps
   * `ng-server-context` on the document for good, so the attribute alone says nothing by then. It
   * does not wait for the application to be stable, which an application with a running timer never
   * is. A server never connects.
   *
   * @param store - The store to bind, such as `sessionStore()`.
   * @param owner - The environment injector that asks. The application's own, if left out.
   * @returns The same binding for the same injector and store.
   */
  bind<S extends object>(
    store: ZitadelBindableStore<S>,
    owner: Injector = this.injector,
  ): BoundResource<S> {
    const bindings = this.bindingsOf(owner);
    const known = bindings.get(store);
    if (known) {
      return known as BoundResource<S>;
    }
    const binding = createResourceBinding(store);
    const state = signal<S>(binding.initial);
    if (this.browser) {
      const hydrating =
        this.application.components.length === 0 &&
        this.document.querySelector("[ng-server-context]") !== null;
      binding.attach(
        {
          mounted: !hydrating,
          afterMount: (start) => {
            afterNextRender(start, { injector: this.injector });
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
    const result = boundResource(state.asReadonly(), binding.fields, binding.refresh);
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
