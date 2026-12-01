/**
 * The client entry contract: the check every SDK's `./client` entry runs, written
 * once. Each SDK's `client.test.ts` imports its own entry and calls
 * {@link describeClientEntry}.
 */

import * as core from "@zitadel/sdk-core/config";
import { describe, expect, it } from "vitest";

/**
 * The configuration helpers every `./client` entry hands on from `@zitadel/sdk-core/config`.
 *
 * Read from the module rather than listed, so a helper added to it is required of every client
 * entry without anyone remembering to add it here.
 */
/** The key under which `@zitadel/api/config` keeps the registered project on `globalThis`. */
const PROJECT_SLOT = Symbol.for("@zitadel/api/config:currentProject");

const HELPERS = Object.entries(core)
  .filter(([, value]) => typeof value === "function")
  .map(([name]) => name);

/**
 * Asserts that an SDK's `./client` entry exports the shared configuration helpers
 * as the very function objects of `@zitadel/sdk-core/config`, so that a fork with
 * the same name and types cannot take their place.
 *
 * A helper the SDK wraps on purpose is named in `wrapped` with the reason; it must
 * still register the handle the shared helpers read.
 *
 * @param entry - The module namespace of the SDK's `./client` entry.
 * @param wrapped - The helpers the SDK wraps, each with why.
 */
export function describeClientEntry(
  entry: object,
  wrapped: Readonly<Partial<Record<"configureZitadel", string>>> = {},
): void {
  const exports = entry as Record<string, unknown>;
  const original = core as Record<string, unknown>;
  const shared = HELPERS.filter((name) => !(name in wrapped));

  describe("the client entry", () => {
    it.each(shared)("exports %s as the very function @zitadel/sdk-core/config exports", (name) => {
      expect(exports[name]).toBeTypeOf("function");
      expect(exports[name]).toBe(original[name]);
    });

    it.each(Object.entries(wrapped))("wraps %s for a reason: %s", (name, why) => {
      expect(why.trim()).not.toBe("");
      expect(exports[name]).toBeTypeOf("function");
      expect(exports[name]).not.toBe(original[name]);
    });

    if (wrapped.configureZitadel !== undefined) {
      it("registers the handle the shared getZitadelConfig returns", () => {
        const slots = globalThis as Record<symbol, unknown>;
        const before = slots[PROJECT_SLOT];
        slots[PROJECT_SLOT] = null;
        try {
          const configure = exports.configureZitadel as typeof core.configureZitadel;
          const project = configure({ projectId: "client-entry-wrapper" });

          expect(core.getZitadelConfig()).toBe(project);
        } finally {
          slots[PROJECT_SLOT] = before;
        }
      });
    }
  });
}
