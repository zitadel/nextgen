import { describe, expect, it } from "vitest";

import { syncStates } from "./states.js";

describe("syncStates", () => {
  it("adds the states that are on and removes those that are off", () => {
    const states = new Set<string>(["loading"]);

    syncStates(states, {
      loading: false,
      empty: true,
    });

    expect([...states]).toEqual(["empty"]);
  });

  it("does nothing where the platform has no custom states", () => {
    expect(() => {
      syncStates(undefined, { loading: true });
    }).not.toThrow();
  });

  it("leaves a browser that refuses the name without states", () => {
    class Refusing extends Set<string> {
      override add(name: string): this {
        throw new SyntaxError(name);
      }
    }

    expect(() => {
      syncStates(new Refusing(), { loading: true });
    }).not.toThrow();
  });
});
