/**
 * Test-only stub for Nuxt's auto-import virtual module `#imports`. Vitest
 * resolves `#imports` to this file (see `vitest.config.ts`) so the middleware
 * source under test can `import { useRuntimeConfig } from '#imports'` without
 * pulling in the Nuxt module-resolver. Returns whatever vitest tests set via
 * `setRuntimeConfig`, defaulting to an empty `zitadel` block, and via
 * `setRouteRules`, defaulting to no rule for any route.
 */
type RuntimeConfig = Record<string, unknown>;

let current: RuntimeConfig = { zitadel: {} };

export function setRuntimeConfig(value: RuntimeConfig): void {
  current = value;
}

export function useRuntimeConfig(): RuntimeConfig {
  return current;
}

type RouteRules = Record<string, unknown>;

let rules: RouteRules = {};

export function setRouteRules(value: RouteRules): void {
  rules = value;
}

export function getRouteRules(): RouteRules {
  return rules;
}
