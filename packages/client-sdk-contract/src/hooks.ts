import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

export type HookKind = "session" | "user";

export interface HookView {
  status(): string | null;
  name(): string | null;
  unmount(): void;
}

export interface HookGlue {
  reset(): void;
  signIn(): void;
  mount(kind: HookKind, options: { withoutProject?: boolean }): Promise<HookView>;
}

export function describeHookCases(glue: HookGlue): void {
  describe.each(["session", "user"] as const)("the %s hook", (kind) => {
    beforeEach(() => {
      glue.reset();
    });

    afterEach(() => {
      glue.reset();
    });

    it("reports unauthenticated when nobody is signed in", async () => {
      const view = await glue.mount(kind, {});

      await vi.waitFor(() => {
        expect(view.status()).toBe("unauthenticated");
      });
    });

    it("reports the signed-in identity", async () => {
      glue.signIn();
      const view = await glue.mount(kind, {});

      await vi.waitFor(() => {
        expect(view.status()).toBe("authenticated");
        expect(view.name()).toBe("Bob");
      });
    });

    it("reports a missing project as an error", async () => {
      const view = await glue.mount(kind, { withoutProject: true });

      await vi.waitFor(() => {
        expect(view.status()).toBe("error");
      });
    });

    it("shows the current sign-in state to a copy mounted after an earlier copy unmounted", async () => {
      const earlier = await glue.mount(kind, {});
      earlier.unmount();
      glue.signIn();
      const later = await glue.mount(kind, {});

      await vi.waitFor(() => {
        expect(later.status()).toBe("authenticated");
        expect(later.name()).toBe("Bob");
      });
    });
  });
}
