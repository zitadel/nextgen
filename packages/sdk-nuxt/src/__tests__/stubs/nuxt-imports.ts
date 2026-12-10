/**
 * Test-only stub for Nuxt's auto-import virtual module `#imports`. Vitest
 * resolves `#imports` to this file (see `vitest.config.ts`) so the middleware
 * source under test can `import { useRuntimeConfig } from '#imports'` without
 * pulling in the Nuxt module-resolver. Returns whatever vitest tests set via
 * `setRuntimeConfig`, defaulting to an empty `zitadel` block.
 */
type RuntimeConfig = Record<string, unknown>;

let current: RuntimeConfig = { zitadel: {} };

export function setRuntimeConfig(value: RuntimeConfig): void {
  current = value;
}

export function useRuntimeConfig(): RuntimeConfig {
  return current;
}

type Hook = (...args: unknown[]) => unknown;

const hooks = new Map<string, Hook[]>();

/**
 * Registers a Nitro runtime hook, as a server plugin of the app does with `nitroApp.hooks.hook`.
 * Returns the function that removes it.
 */
export function hookNitro(name: string, hook: Hook): () => void {
  hooks.set(name, [...(hooks.get(name) ?? []), hook]);
  return () =>
    hooks.set(
      name,
      (hooks.get(name) ?? []).filter((h) => h !== hook),
    );
}

export function useNitroApp(): {
  hooks: { callHook(name: string, ...args: unknown[]): Promise<void> };
} {
  return {
    hooks: {
      async callHook(name, ...args) {
        for (const hook of hooks.get(name) ?? []) {
          await hook(...args);
        }
      },
    },
  };
}
