/**
 * Under test, `#imports` is the stub `nuxt-imports.ts` (`vitest.config.ts` aliases it). The specs
 * are typed with the node part, whose `#imports` is Nuxt's app imports, and those lack Nitro's
 * `useNitroApp`, which the server handler that the vouch specs load imports. This augments Nuxt's
 * `#imports` with that one name, typed as the stub the specs run with; it replaces nothing, and
 * only the test program includes it. It cannot share the stub's base name: the compiler skips a
 * `.d.ts` beside a `.ts` of the same name.
 */
import type { useNitroApp as stubUseNitroApp } from "./nuxt-imports.ts";

declare module "#imports" {
  export const useNitroApp: typeof stubUseNitroApp;
}
