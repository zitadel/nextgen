import { afterEach, beforeEach, describe, expect, it as vitestIt, type TestAPI, vi } from "vitest";

import table from "./hooks.json" with { type: "json" };

/**
 * One resource that every UI SDK binds to a hook.
 *
 * The contract spec in `sdk-core` reads the same rows from `hooks.json`, so a new resource is one
 * row there: the shared cases run its hook in every UI SDK, and the contract spec checks its names
 * and its hook summary.
 */
export interface HookRow {
  /**
   * The resource word, which keys the hook in each SDK's `public-api.json` entry.
   */
  readonly kind: string;
  /**
   * The store that every UI SDK and every widget entry exports, such as `sessionStore`.
   */
  readonly store: string;
  /**
   * The type names that every UI SDK and every widget entry exports for the resource.
   */
  readonly names: readonly string[];
  /**
   * The file stem of the hook in each UI SDK: `hooks/<stem>.ts`, and `inject-<stem>.ts` in Angular.
   */
  readonly stem: string;
  /**
   * The start of the hook's TSDoc summary, which finds the block whose prose every SDK shares.
   */
  readonly summary: string;
}

/**
 * The resources that every UI SDK binds to a hook, one row each.
 */
export const HOOKS: readonly HookRow[] = table;

/**
 * The resource word of a row in {@link HOOKS}.
 */
export type HookKind = HookRow["kind"];

export interface HookView {
  status(): string | null;
  name(): string | null;
  unmount(): void;
}

export interface HookGlue {
  /**
   * The kinds this SDK's `mount` can mount, so a row added to {@link HOOKS} without glue fails.
   */
  readonly kinds: readonly HookKind[];
  reset(): void;
  signIn(): void;
  mount(kind: HookKind, options: { withoutProject?: boolean }): Promise<HookView>;
}

export function describeHookCases(glue: HookGlue, test: TestAPI = vitestIt): void {
  test("mounts the hook of every resource in the table", () => {
    expect([...glue.kinds].sort()).toEqual(HOOKS.map((row) => row.kind).sort());
  });

  test("refuses to mount the hook of a kind that is not in the table", async () => {
    await expect(glue.mount("unknown", {})).rejects.toThrow('"unknown"');
  });

  describe.each(HOOKS.map((row) => row.kind))("the %s hook", (kind) => {
    beforeEach(() => {
      glue.reset();
    });

    afterEach(() => {
      glue.reset();
    });

    test("reports unauthenticated when nobody is signed in", async () => {
      const view = await glue.mount(kind, {});

      await vi.waitFor(() => {
        expect(view.status()).toBe("unauthenticated");
      });
    });

    test("reports the signed-in identity", async () => {
      glue.signIn();
      const view = await glue.mount(kind, {});

      await vi.waitFor(() => {
        expect(view.status()).toBe("authenticated");
        expect(view.name()).toBe("Bob");
      });
    });

    test("reports a missing project as an error", async () => {
      const view = await glue.mount(kind, { withoutProject: true });

      await vi.waitFor(() => {
        expect(view.status()).toBe("error");
      });
    });

    test("shows the current sign-in state to a copy mounted after an earlier copy unmounted", async () => {
      vi.useFakeTimers();
      try {
        const earlier = await glue.mount(kind, {});
        await vi.waitFor(() => {
          expect(earlier.status()).toBe("unauthenticated");
        });
        earlier.unmount();
        // Run every pending timer, including the one-second retention window that starts
        // once the earlier copy's unmount has released the store.
        await vi.runAllTimersAsync();
        glue.signIn();
        const later = await glue.mount(kind, {});

        await vi.waitFor(() => {
          expect(later.status()).toBe("authenticated");
          expect(later.name()).toBe("Bob");
        });
      } finally {
        vi.useRealTimers();
      }
    });
  });
}
