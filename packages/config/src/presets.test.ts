import { describe, expect, it } from "vitest";

import {
  DEFAULT_SETUP_PRESET,
  getDefaultHumanUserSchema,
  getDefaultLoginFlow,
  SETUP_PRESETS,
} from "./defaults.js";
import { flowConfigSchema, schemaConfigSchema } from "./schemas.js";
import { validateFlowDefinition } from "./validation/index.js";

/**
 * Preset hygiene: every shipped bundle must be a flow the server would
 * accept, judged by the same validator `plan`/`apply` run. A preset that
 * fails here would fail every fresh `zitadel project create`.
 */
describe.each([...SETUP_PRESETS])("preset %s", (preset) => {
  it("renders a schema that passes the config Zod", () => {
    const schema = getDefaultHumanUserSchema({ preset });
    expect(schemaConfigSchema.safeParse(schema).success).toBe(true);
  });

  it("renders a flow that passes the config Zod and validates cleanly against its schema", () => {
    const schema = getDefaultHumanUserSchema({ preset });
    const flow = getDefaultLoginFlow({ preset });
    expect(flowConfigSchema.safeParse(flow).success).toBe(true);
    expect(validateFlowDefinition(flow, schema as object)).toEqual([]);
  });

  it("keeps the objectType stable across presets (same user type, different journey)", () => {
    const schema = getDefaultHumanUserSchema({ preset }) as { objectType?: string };
    expect(schema.objectType).toBe("human-user");
  });
});

describe("preset selection", () => {
  it("defaults to password-first", () => {
    expect(DEFAULT_SETUP_PRESET).toBe("password-first");
    expect(getDefaultLoginFlow()).toEqual(getDefaultLoginFlow({ preset: "password-first" }));
  });

  it("rejects an unknown preset naming the known ones", () => {
    expect(() => getDefaultLoginFlow({ preset: "topt-first" })).toThrowError(
      /unknown setup preset "topt-first".*password-first.*passkey-first.*password-passkey/,
    );
  });

  it("rejects prototype-chain keys as unknown presets", () => {
    for (const preset of ["__proto__", "constructor", "toString"]) {
      expect(() => getDefaultLoginFlow({ preset })).toThrowError(/unknown setup preset/);
      expect(() => getDefaultHumanUserSchema({ preset })).toThrowError(/unknown setup preset/);
    }
  });
});

describe("passkey-first preset shape", () => {
  const schema = getDefaultHumanUserSchema({ preset: "passkey-first" }) as unknown as {
    "x-auth-methods": Record<string, { enabled: boolean }>;
    required: string[];
  };
  const flow = getDefaultLoginFlow({ preset: "passkey-first" });

  // The schema says which methods exist; the order they are offered in is the
  // flow's, from its entry step (asserted below).
  it("enables passkey and keeps password as the fallback method", () => {
    expect(schema["x-auth-methods"].passkey).toEqual({ enabled: true });
    expect(schema["x-auth-methods"].password).toEqual({ enabled: true });
  });

  it("keeps email required so the fallback path always works", () => {
    expect(schema.required).toContain("email");
  });

  it("enters login on a fields-less passkey step with an email fallback", () => {
    expect(flow.purposes).toMatchObject({ login: "passkey-first", register: "register" });
    const entry = flow.steps.find((s) => s.name === "passkey-first");
    expect(entry?.fields ?? []).toEqual([]);
    expect(entry?.actions?.[0]).toMatchObject({ kind: "passkey", primary: true });
    expect(entry?.transitions).toMatchObject({
      passkey: { target: "done" },
      email_fallback: { target: "identifier" },
      register: { purpose: "register" },
    });
    // The step looks up no identifier, so it can never raise user_not_found.
    expect(entry?.transitions).not.toHaveProperty("user_not_found");
  });

  it("registers with the passkey as the primary action", () => {
    const register = flow.steps.find((s) => s.name === "register");
    expect(register?.actions?.[0]).toMatchObject({ kind: "passkey_register", primary: true });
  });
});

describe("password-passkey preset shape", () => {
  const flow = getDefaultLoginFlow({ preset: "password-passkey" });

  /**
   * Finds a step of the preset's flow by name.
   *
   * @param name - The step's name.
   * @returns The step, or undefined when the flow has none by that name.
   */
  function step(name: string) {
    return flow.steps.find((s) => {
      return s.name === name;
    });
  }

  it("enters login on the identifier step, as password-first does", () => {
    expect(flow.purposes).toMatchObject({ login: "identifier", register: "register" });
  });

  it("offers a passkey sign-in on the identifier step for users without a password", () => {
    expect(step("identifier")?.actions).toContainEqual(
      expect.objectContaining({ name: "passkey", kind: "passkey", primary: false }),
    );
    expect(step("identifier")?.transitions).toMatchObject({ passkey: { target: "done" } });
  });

  it("sends a verified password to the passkey step", () => {
    expect(step("password")?.transitions).toMatchObject({ submit: { target: "passkey" } });
  });

  it("lets the passkey step use, create or skip a passkey", () => {
    const passkey = step("passkey");
    expect(passkey?.fields ?? []).toEqual([]);
    expect(
      passkey?.actions?.map((action) => {
        return [action.name, action.kind, action.primary];
      }),
    ).toEqual([
      ["passkey", "passkey", true],
      ["passkey_register", "passkey_register", false],
      ["skip", "navigate", false],
    ]);
    expect(passkey?.transitions).toEqual({
      passkey: { target: "done" },
      passkey_register: { target: "done" },
      skip: { target: "done" },
    });
  });

  it("sends a new user to a passkey step that only creates or skips", () => {
    expect(step("register-password")?.transitions).toMatchObject({
      submit: { target: "register-passkey" },
    });
    const registerPasskey = step("register-passkey");
    expect(
      registerPasskey?.actions?.map((action) => {
        return [action.name, action.kind, action.primary];
      }),
    ).toEqual([
      ["passkey_register", "passkey_register", true],
      ["skip", "navigate", false],
    ]);
    expect(registerPasskey?.transitions).toEqual({
      passkey_register: { target: "done" },
      skip: { target: "done" },
    });
  });
});
