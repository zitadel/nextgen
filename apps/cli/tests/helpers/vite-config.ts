/** A Vite config as create-vite leaves it, before setup merged anything into it. */
export const BARE_VITE_CONFIG =
  'import { defineConfig } from "vite";\n\nexport default defineConfig({});\n';

/** The target setup writes: `ZITADEL_URL`, then the fallback it carries as a string literal. */
const SERVER_ADDRESS_TARGET = /target: \(\(url\) => \{[\s\S]*?\|\| "[^"]*"\),\n(?:[\t ]*\n)?/;

/**
 * `config` as setup wrote it before the proxy read `ZITADEL_URL`: a v3 entry
 * whose target fixes `address`.
 */
export function withFixedAddress(config: string, address: string): string {
  if (!SERVER_ADDRESS_TARGET.test(config) || !config.includes("/* zitadel:proxy:v4 */")) {
    throw new Error("expected the v4 proxy that reads ZITADEL_URL");
  }
  return config
    .replace(SERVER_ADDRESS_TARGET, `target: ${JSON.stringify(address)},\n`)
    .replace("/* zitadel:proxy:v4 */", "/* zitadel:proxy:v3 */");
}
