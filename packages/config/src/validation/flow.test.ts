import { existsSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

import { describe, expect, it } from "vitest";

import { getDefaultHumanUserSchema, getDefaultLoginFlow } from "../defaults.js";
import {
  FLOW_PURPOSES,
  FLOW_VALIDATION_RULES,
  PURPOSE_FLIP_TARGETS,
  RESERVED_OUTCOMES,
  validateFlowDefinition,
  type FlowValidationRuleId,
  type FlowValidationIssue,
} from "./index.js";

// ── fixtures ─────────────────────────────────────────────────────────────────

const schema = getDefaultHumanUserSchema() as unknown as Record<string, unknown>;

/** The default schema with sso enabled, for a flow whose step offers a provider. */
const ssoSchema = structuredClone(schema);
(ssoSchema["x-auth-methods"] as Record<string, unknown>).sso = {
  enabled: true,
  providers: ["google"],
};

/** Mutable view over a fixture step; `step()` asserts presence. */
type TestStep = {
  name: string;
  fields: string[];
  actions: Array<{ name: string; kind: string; primary?: boolean; text_key?: string }>;
  transitions: Record<string, { target?: string; action?: string; purpose?: string }>;
  sso_providers?: string[];
  team_connections?: boolean;
  on_success?: string;
  complete?: string;
};

type TestFlow = {
  name: string;
  user_schema: string;
  purposes: Record<string, string>;
  steps: Array<Partial<TestStep> & { name: string }>;
};

/** Deep-cloned default login flow, including verification and recovery. */
function fullFlow(): TestFlow {
  return structuredClone(getDefaultLoginFlow()) as unknown as TestFlow;
}

/**
 * The default login flow without its email verification and recovery legs:
 * sign-in and sign-up only, the register password step going straight to
 * `done`. Most rules below are about that core shape; trimming a purpose
 * from it must not also have to unpick the recovery wiring.
 */
function flow(): TestFlow {
  const def = fullFlow();
  delete def.purposes.recovery;
  const password = step(def, "password");
  password.actions = password.actions.filter((a) => a.name !== "recover");
  delete password.transitions.recover;
  step(def, "register-password").transitions.submit = { target: "done" };
  const dropped = new Set(["verify", "forgot", "totp", "new_password"]);
  def.steps = def.steps.filter((s) => !dropped.has(s.name));
  return def;
}

/**
 * The default flow with passkey put back on `identifier`, `password` and
 * `register`.
 *
 * The shipped default offers no passkey action — it was removed after testers
 * hit broken passkey legs — but `schema/passkey-actions` is a rule about any
 * definition, not about the default, so the tests below build the shape the
 * rule guards rather than assuming the default still carries it.
 */
function passkeyFlow(): TestFlow {
  const def = flow();
  const identifier = step(def, "identifier");
  identifier.actions.push({ name: "passkey", kind: "passkey" });
  identifier.transitions.passkey = { target: "done" };
  const password = step(def, "password");
  password.actions.push({ name: "passkey", kind: "passkey" });
  password.transitions.passkey = { target: "done" };
  const register = step(def, "register");
  register.actions.push({ name: "passkey_register", kind: "passkey_register" });
  register.transitions.passkey_register = { target: "done" };
  return def;
}

function step(def: TestFlow, name: string): TestStep {
  const found = def.steps.find((s) => s.name === name);
  if (!found) throw new Error(`fixture step ${name} missing`);
  return found as TestStep;
}

function errors(issues: FlowValidationIssue[]): FlowValidationIssue[] {
  return issues.filter((i) => i.severity === "error");
}

function warnings(issues: FlowValidationIssue[]): FlowValidationIssue[] {
  return issues.filter((i) => i.severity === "warning");
}

function messages(issues: FlowValidationIssue[]): string[] {
  return issues.map((i) => i.message);
}

// ── positives ────────────────────────────────────────────────────────────────

describe("validateFlowDefinition — valid flows", () => {
  it("accepts the default login flow against the default schema", () => {
    expect(validateFlowDefinition(fullFlow(), schema)).toEqual([]);
  });

  it("accepts the default flow without a schema (flow-local rules only)", () => {
    expect(validateFlowDefinition(fullFlow())).toEqual([]);
  });

  it("accepts the default flow without its verification and recovery legs", () => {
    expect(validateFlowDefinition(flow(), schema)).toEqual([]);
  });

  it("ships sign-up verification and password recovery in the default flow", () => {
    const def = fullFlow();
    expect(def.purposes.recovery).toBe("forgot");
    expect(step(def, "register-password").transitions.submit).toEqual({ target: "verify" });
    expect(step(def, "password").transitions.recover).toEqual({ purpose: "recovery" });
    expect(step(def, "new_password").on_success).toBe("set_password");
  });

  it("does not treat an undesignated unique field as an identifier", () => {
    // Mirrors the Go resolver (ADR 057): x-unique alone no longer carries
    // the identifier challenge, so the login path loses its identifier and
    // the on_success manifest fails upstream.
    const undesignated = structuredClone(schema);
    delete undesignated["x-identifier"];
    const msgs = messages(errors(validateFlowDefinition(flow(), undesignated)));
    expect(msgs.some((m) => m.includes('requires "identifier" to be collected upstream'))).toBe(
      true,
    );
  });

  it("accepts a login-only flow without user_not_found (no register purpose)", () => {
    const def = flow();
    def.purposes = { login: "identifier" };
    delete step(def, "identifier").transitions.user_not_found;
    // A login-only flow has no register purpose to switch to: drop the
    // default's purpose-switch navigation along with the register steps.
    delete step(def, "identifier").transitions.register;
    step(def, "identifier").actions = step(def, "identifier").actions.filter(
      (a) => a.name !== "register",
    );
    // register/register-password become unreachable; drop them.
    def.steps = def.steps.filter((s) => ["identifier", "password", "done"].includes(s.name));
    // The default schema requires email, still collected on identifier.
    expect(validateFlowDefinition(def, schema)).toEqual([]);
  });

  it("accepts cross-flow switch/pivot transitions without local targets", () => {
    const def = flow();
    step(def, "password").transitions.recover = {
      target: "recovery-flow",
      action: "pivot",
    };
    step(def, "password").actions.push({ name: "recover", kind: "navigate" });
    expect(errors(validateFlowDefinition(def, schema))).toEqual([]);
  });

  it("accepts cycles that can reach a terminal step", () => {
    const def = flow();
    // password → identifier → password is a cycle; both reach done.
    step(def, "password").transitions.back_to_identifier = { target: "identifier" };
    step(def, "password").actions.push({ name: "back_to_identifier", kind: "navigate" });
    expect(validateFlowDefinition(def, schema)).toEqual([]);
  });
});

// ── phase 1/2: step names + definition ───────────────────────────────────────

describe("step-names / definition", () => {
  it("rejects duplicate step names", () => {
    const def = flow();
    def.steps.push(structuredClone(step(def, "password")));
    const issues = validateFlowDefinition(def);
    expect(messages(issues)).toContain('duplicate step name "password"');
  });

  it.each(["consent", "account_choice"])("rejects a step named %s", (name) => {
    const def = flow();
    step(def, "password").name = name;
    expect(messages(validateFlowDefinition(def))).toContain(
      `step name "${name}" is reserved for a step the engine inserts`,
    );
  });

  it("rejects a flow with no purposes", () => {
    const def = flow();
    def.purposes = {};
    expect(messages(validateFlowDefinition(def))).toContain("no purposes defined");
  });

  it("rejects an invalid purpose name", () => {
    const def = flow();
    def.purposes.signup = "register";
    expect(messages(validateFlowDefinition(def))).toContain("'signup' is not a valid purpose");
  });

  it("rejects an empty entry step", () => {
    const def = flow();
    def.purposes.login = "";
    expect(messages(validateFlowDefinition(def))).toContain(
      "initial step for purpose 'login' is empty",
    );
  });

  it("rejects an entry step that is not a step", () => {
    const def = flow();
    def.purposes.login = "start";
    expect(messages(validateFlowDefinition(def))).toContain(
      'purpose "login" targets unknown entry-point step "start"',
    );
  });
});

// ── phase 3: steps ───────────────────────────────────────────────────────────

describe("steps", () => {
  it("rejects a terminal step that also declares capabilities", () => {
    const def = flow();
    step(def, "done").fields = ["email"];
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "done" is terminal (complete is set) but has fields, actions, transitions, gates, sso_providers, or team_connections',
    );
  });

  it("rejects empty and duplicate field entries", () => {
    const def = flow();
    step(def, "identifier").fields = ["", "email", "email"];
    const msgs = messages(validateFlowDefinition(def));
    expect(msgs).toContain('step "identifier": field entry is empty');
    expect(msgs).toContain('step "identifier": duplicate field "email"');
  });

  it("rejects unnamed, duplicate, kindless, and reserved actions", () => {
    const def = flow();
    const s = step(def, "identifier");
    s.actions.push({ name: "", kind: "submit" });
    s.actions.push({ name: "submit", kind: "submit" });
    s.actions.push({ name: "extra", kind: "" });
    s.transitions.extra = { target: "done" };
    const msgs = messages(validateFlowDefinition(def));
    expect(msgs).toContain('step "identifier": action has empty name');
    expect(msgs).toContain('step "identifier": duplicate action "submit"');
    expect(msgs).toContain('step "identifier": action "extra" has no kind');
  });

  it("rejects a declared back action by kind and by name", () => {
    const def = flow();
    const s = step(def, "identifier");
    s.actions.push({ name: "rewind", kind: "back" });
    s.transitions.rewind = { target: "done" };
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": action "rewind" has kind=back, which is engine-injected and cannot be declared',
    );

    const def2 = flow();
    const s2 = step(def2, "identifier");
    s2.actions.push({ name: "back", kind: "navigate" });
    s2.transitions.back = { target: "done" };
    expect(messages(validateFlowDefinition(def2))).toContain(
      'step "identifier": action name "back" is reserved for engine-injected back navigation',
    );
  });

  it("rejects a declared action named sso", () => {
    const def = flow();
    const s = step(def, "identifier");
    s.actions.push({ name: "sso", kind: "navigate" });
    s.transitions.sso = { target: "done" };
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": action name "sso" is reserved for sso submissions',
    );
  });

  it.each(RESERVED_OUTCOMES)("rejects a declared action named %s", (outcome) => {
    const def = flow();
    const s = step(def, "identifier");
    s.actions.push({ name: outcome, kind: "navigate" });
    s.transitions[outcome] = { target: "done" };
    expect(messages(validateFlowDefinition(def))).toContain(
      `step "identifier": action name "${outcome}" is reserved for flow outcomes`,
    );
  });

  it("rejects a non-terminal step that does nothing", () => {
    const def = flow();
    def.steps.push({ name: "idle", transitions: { user_not_found: { target: "done" } } });
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "idle" is non-terminal but has no fields, actions, sso_providers, gates, or transitions.sso_authenticated',
    );
  });

  it("rejects sso_providers without transitions.sso_authenticated", () => {
    const def = flow();
    const s = step(def, "identifier");
    s.sso_providers = ["idp"];
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": has sso_providers but is missing transitions.sso_authenticated',
    );
  });

  it("rejects team_connections without transitions.sso_authenticated", () => {
    const def = flow();
    const s = step(def, "identifier");
    s.team_connections = true;
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": has team_connections but is missing transitions.sso_authenticated',
    );
  });

  it("rejects an action without a matching transition", () => {
    const def = flow();
    delete step(def, "identifier").transitions.register;
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": action "register" has no matching transition',
    );
  });

  it("rejects a transition key that is neither action nor reserved outcome", () => {
    const def = flow();
    step(def, "identifier").transitions.jump = { target: "done" };
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": transition key "jump" is not an action name or reserved outcome (user_not_found, user_already_exists, sso_user_not_found, sso_authenticated, totp_required)',
    );
  });

  for (const outcome of ["sso_authenticated", "sso_user_not_found"]) {
    it(`rejects purpose or action on ${outcome}`, () => {
      for (const transition of [
        { target: "register", purpose: "register" },
        { target: "other-flow", action: "switch" },
      ]) {
        const def = flow();
        step(def, "identifier").transitions[outcome] = transition;
        expect(messages(validateFlowDefinition(def))).toContain(
          `step "identifier": transition "${outcome}" is an sso outcome and cannot declare purpose or action`,
        );
      }
    });
  }

  it("accepts purpose on the shared user_already_exists", () => {
    const def = flow();
    step(def, "register").transitions.user_already_exists = {
      target: "identifier",
      purpose: "login",
    };
    expect(errors(validateFlowDefinition(def))).toEqual([]);
  });

  it("collects issues across independent steps", () => {
    const def = flow();
    step(def, "identifier").transitions.jump = { target: "done" };
    step(def, "password").transitions.hop = { target: "done" };
    expect(errors(validateFlowDefinition(def))).toHaveLength(2);
  });
});

// ── phase 4: graph / cycles / switch ─────────────────────────────────────────

describe("graph / cycles / switch", () => {
  it("rejects a local transition to an unknown step", () => {
    const def = flow();
    step(def, "password").transitions.submit = { target: "nowhere" };
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "password": transition "submit" targets unknown step "nowhere"',
    );
  });

  it("rejects a cross-flow transition with an invalid action", () => {
    const def = flow();
    step(def, "password").transitions.submit = { target: "other-flow", action: "jump" };
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "password": transition "submit" has invalid action "jump"',
    );
  });

  it("accepts the default flow's purpose-switch navigations", () => {
    // The default flow ships them (identifier → register, register →
    // identifier); the blanket valid-flow test covers this, but pin the
    // shape here so the graph rules keep accepting it explicitly.
    const def = flow();
    expect(step(def, "identifier").transitions.register).toEqual({ purpose: "register" });
    expect(step(def, "register").transitions.sign_in).toEqual({ purpose: "login" });
    expect(errors(validateFlowDefinition(def, schema))).toEqual([]);
  });

  it("rejects a transition that declares both purpose and action", () => {
    const def = flow();
    step(def, "identifier").transitions.register = {
      target: "register",
      purpose: "register",
      action: "switch",
    };
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": transition "register" declares both purpose and action; a transition either re-purposes locally or targets another flow',
    );
  });

  it("rejects a purposed transition to a purpose the flow does not serve", () => {
    const def = flow();
    step(def, "identifier").transitions.register = {
      target: "register",
      purpose: "recovery",
    };
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": transition "register" re-purposes to "recovery", which this definition does not serve',
    );
  });

  it("reports only the unserved purpose for a purpose switch with no target, as Go does", () => {
    const def = flow();
    step(def, "identifier").transitions.register = { purpose: "recovery" };
    const found = messages(validateFlowDefinition(def));
    expect(found).toContain(
      'step "identifier": transition "register" re-purposes to "recovery", which this definition does not serve',
    );
    expect(found.filter((m) => m.includes("unknown step"))).toEqual([]);
  });

  it("rejects a purposed transition that misses the purpose's entry step", () => {
    const def = flow();
    step(def, "identifier").transitions.register = {
      target: "password",
      purpose: "register",
    };
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": transition "register" re-purposes to "register" but targets "password"; it must target that purpose\'s entry step "register"',
    );
  });

  it("rejects an unknown purpose value on a transition", () => {
    const def = flow();
    step(def, "identifier").transitions.register = {
      target: "register",
      purpose: "shopping",
    };
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": transition "register" has invalid purpose',
    );
  });

  it("rejects an unreachable step", () => {
    const def = flow();
    def.steps.push({
      name: "island",
      fields: ["email"],
      actions: [{ name: "submit", kind: "submit" }],
      transitions: { submit: { target: "done" } },
    });
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "island" is unreachable from any entry point',
    );
  });

  it("rejects a trapped cycle with no path out", () => {
    const def = flow();
    def.steps.push(
      {
        name: "loop-a",
        actions: [{ name: "next", kind: "navigate" }],
        transitions: { next: { target: "loop-b" } },
      },
      {
        name: "loop-b",
        actions: [{ name: "next", kind: "navigate" }],
        transitions: { next: { target: "loop-a" } },
      },
    );
    step(def, "identifier").transitions.detour = { target: "loop-a" };
    step(def, "identifier").actions.push({ name: "detour", kind: "navigate" });
    const msgs = messages(validateFlowDefinition(def));
    expect(msgs).toContain('step "loop-a" is trapped: no path to a terminal step or another flow');
    expect(msgs).toContain('step "loop-b" is trapped: no path to a terminal step or another flow');
  });

  it("warns, without rejecting, about a login entry without user_not_found when register is wired", () => {
    const def = flow();
    delete step(def, "identifier").transitions.user_not_found;
    const issues = validateFlowDefinition(def, schema);
    expect(errors(issues)).toEqual([]);
    expect(warnings(issues)).toContainEqual({
      severity: "warning",
      rule: "warn/no-purpose-switch",
      message:
        'step "identifier": entry step for purpose "login" has no "user_not_found" transition although "register" is also a purpose: an identifier with no account stays on the step with error.user_not_found instead of continuing as a sign-up',
      step: "identifier",
    });
  });

  it("warns, without rejecting, about a register entry without user_already_exists when login is wired", () => {
    const def = flow();
    delete step(def, "register").transitions.user_already_exists;
    const issues = validateFlowDefinition(def, schema);
    expect(errors(issues)).toEqual([]);
    expect(messages(warnings(issues))).toContain(
      'step "register": entry step for purpose "register" has no "user_already_exists" transition although "login" is also a purpose: an identifier that has an account stays on the step with error.user_already_exists instead of continuing as a sign-in',
    );
  });

  it("does not warn about the switch on an entry step that collects nothing", () => {
    const def = flow();
    def.purposes.login = "passkey-first";
    def.steps.push({
      name: "passkey-first",
      fields: [],
      actions: [{ name: "email_fallback", kind: "navigate" }],
      transitions: { email_fallback: { target: "identifier" } },
    });
    expect(validateFlowDefinition(def, schema)).toEqual([]);
  });

  it("does not warn about the switch on a flow that serves one purpose", () => {
    const def = flow();
    delete def.purposes.register;
    delete step(def, "identifier").transitions.user_not_found;
    def.steps = def.steps.filter((s) => s.name !== "register" && s.name !== "register-password");
    step(def, "identifier").actions = step(def, "identifier").actions.filter(
      (a) => a.name !== "register",
    );
    delete step(def, "identifier").transitions.register;
    expect(validateFlowDefinition(def, schema)).toEqual([]);
  });

  it("accepts a purpose switch that leaves out the target", () => {
    const def = flow();
    step(def, "identifier").transitions.register = { purpose: "register" };
    step(def, "register").transitions.sign_in = { purpose: "login" };
    expect(validateFlowDefinition(def, schema)).toEqual([]);
  });

  it("still rejects a purpose switch whose target is not that purpose's entry step", () => {
    const def = flow();
    step(def, "identifier").transitions.register = { target: "password", purpose: "register" };
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": transition "register" re-purposes to "register" but targets "password"; it must target that purpose\'s entry step "register"',
    );
  });

  it("rejects an explicitly empty target, which the API schema refuses, even with a purpose", () => {
    const def = flow();
    step(def, "identifier").transitions.register = { target: "", purpose: "register" };
    expect(messages(validateFlowDefinition(def))).toEqual([
      'step "identifier": transition "register" has an empty target; leave target out to go to its purpose\'s entry step',
    ]);
  });

  it("rejects a transition with neither a target nor a purpose", () => {
    const def = flow();
    step(def, "identifier").transitions.register = {};
    expect(messages(validateFlowDefinition(def))).toContain(
      'step "identifier": transition "register" has neither a target nor a purpose',
    );
  });

  it("warns, without rejecting, about a transition to another flow, which the engine does not run", () => {
    const def = flow();
    step(def, "identifier").transitions.register = { target: "other-flow", action: "switch" };
    const issues = validateFlowDefinition(def);
    expect(errors(issues)).toEqual([]);
    expect(warnings(issues)).toContainEqual({
      severity: "warning",
      rule: "warn/cross-flow-transition",
      message:
        'step "identifier": transition "register" uses action "switch", which the engine does not run yet: taking it fails with flow.unsupported',
      step: "identifier",
    });
  });

  it("warns, without rejecting, about a reserved purpose", () => {
    const def = flow();
    def.purposes.reauth = "identifier";
    const issues = validateFlowDefinition(def, schema);
    expect(errors(issues)).toEqual([]);
    expect(messages(warnings(issues))).toContain(
      'purpose "reauth" is reserved: the engine does not run its journey yet',
    );
  });
});

// ── phase 5: schema-dependent rules ──────────────────────────────────────────

describe("schema-dependent rules", () => {
  it("rejects a schema with no properties", () => {
    const def = flow();
    expect(messages(validateFlowDefinition(def, { title: "empty" }))).toContain(
      "user schema has no properties",
    );
  });

  it("rejects when required schema fields are collected nowhere (sorted list)", () => {
    const def = flow();
    const withRequired = structuredClone(schema);
    withRequired.required = ["givenName", "email", "familyName"];
    step(def, "identifier").fields = ["email"];
    step(def, "register").fields = ["email"];
    expect(messages(validateFlowDefinition(def, withRequired))).toContain(
      "required fields [familyName givenName] in user schema are missing in the flow definition steps",
    );
  });

  it("rejects a field that is not a schema property", () => {
    const def = flow();
    step(def, "register").fields.push("company");
    expect(messages(validateFlowDefinition(def, schema))).toContain(
      'step "register": flow field: not a property in the user schema: "company"',
    );
  });

  // A nested property is addressed by the same dotted path the attribute
  // store keys it under (walkUserProperty in the Go resolver).
  describe("nested properties", () => {
    const nested = () => {
      const withNested = structuredClone(schema);
      (withNested.properties as Record<string, unknown>).address = {
        type: "object",
        required: ["street"],
        properties: {
          street: { type: "string" },
          city: { type: "string" },
        },
      };
      return withNested;
    };

    it("accepts a nested leaf addressed by its dotted path", () => {
      const def = flow();
      step(def, "register").fields.push("address.street");
      expect(errors(validateFlowDefinition(def, nested()))).toEqual([]);
    });

    it("rejects an unknown nested leaf", () => {
      const def = flow();
      step(def, "register").fields.push("address.country");
      expect(messages(validateFlowDefinition(def, nested()))).toContain(
        'step "register": flow field: not a property in the user schema: "address.country"',
      );
    });

    it("rejects a path through a scalar intermediate", () => {
      const def = flow();
      step(def, "register").fields.push("email.domain");
      expect(messages(validateFlowDefinition(def, nested()))).toContain(
        'step "register": flow field: not a property in the user schema: "email.domain"',
      );
    });

    it("rejects naming the object itself", () => {
      const def = flow();
      step(def, "register").fields.push("address");
      expect(messages(validateFlowDefinition(def, nested()))).toContain(
        'step "register": flow field: not a scalar property, name a nested leaf instead: "address"',
      );
    });

    it("demands a required object's required leaf by its path", () => {
      const withRequired = nested();
      withRequired.required = ["address"];
      const def = flow();
      step(def, "identifier").fields = ["email"];
      step(def, "register").fields = ["email"];
      expect(messages(validateFlowDefinition(def, withRequired))).toContain(
        "required fields [address.street] in user schema are missing in the flow definition steps",
      );
    });

    it("covers a required object without its own required by any leaf beneath it", () => {
      const withRequired = structuredClone(schema);
      (withRequired.properties as Record<string, unknown>).address = {
        type: "object",
        properties: {
          street: { type: "string" },
          city: { type: "string" },
        },
      };
      withRequired.required = ["address"];
      const def = flow();
      step(def, "register").fields.push("address.city");
      expect(errors(validateFlowDefinition(def, withRequired))).toEqual([]);
    });

    // An optional object exists in the collected document only because a
    // step collected something beneath it, and from that point the
    // document validator enforces its `required` list.
    it("demands an optional object's required leaf once a step collects into it", () => {
      const def = flow();
      step(def, "register").fields.push("address.city");
      expect(messages(validateFlowDefinition(def, nested()))).toContain(
        "required fields [address.street] in user schema are missing in the flow definition steps",
      );
    });

    it("accepts an optional object whose required leaf is collected too", () => {
      const def = flow();
      step(def, "register").fields.push("address.city", "address.street");
      expect(errors(validateFlowDefinition(def, nested()))).toEqual([]);
    });

    it("demands nothing from an optional object no step collects into", () => {
      const def = flow();
      expect(errors(validateFlowDefinition(def, nested()))).toEqual([]);
    });

    // The same rule one level down: `geo` is optional inside `address`,
    // which is itself required, so the descent has to keep alternating
    // between required names and materialized ones.
    it("demands the leaf of an optional object nested in a required one", () => {
      const withGeo = structuredClone(schema);
      withGeo.required = ["address"];
      (withGeo.properties as Record<string, unknown>).address = {
        type: "object",
        required: ["street"],
        properties: {
          street: { type: "string" },
          city: { type: "string" },
          geo: {
            type: "object",
            required: ["lat"],
            properties: { lat: { type: "string" }, lng: { type: "string" } },
          },
        },
      };
      const def = flow();
      step(def, "register").fields.push("address.street", "address.geo.lng");
      expect(messages(validateFlowDefinition(def, withGeo))).toContain(
        "required fields [address.geo.lat] in user schema are missing in the flow definition steps",
      );
    });

    it("rejects a property carrying items but no type", () => {
      const withItems = structuredClone(schema);
      (withItems.properties as Record<string, unknown>).tags = { items: { type: "string" } };
      const def = flow();
      step(def, "register").fields.push("tags");
      expect(messages(validateFlowDefinition(def, withItems))).toContain(
        'step "register": flow field: not a scalar property, name a nested leaf instead: "tags"',
      );
    });
  });

  it("rejects an ambiguous JSON type union but accepts the nullable idiom", () => {
    const withUnions = structuredClone(schema);
    (withUnions.properties as Record<string, unknown>).mixed = { type: ["string", "number"] };
    (withUnions.properties as Record<string, unknown>).nullable = { type: ["null", "string"] };
    const def = flow();
    step(def, "register").fields.push("mixed", "nullable");
    const msgs = messages(validateFlowDefinition(def, withUnions));
    expect(msgs).toContain('step "register": flow field: unsupported JSON type: [string number]');
    expect(msgs).not.toContain('step "register": flow field: unsupported JSON type: [null string]');
  });

  // The nullable idiom reduces before the composite test, so a nullable
  // object is still an object. Reading the raw union instead would match
  // none of the composite clauses and accept it as a scalar.
  it("rejects a nullable object", () => {
    const withNullableObject = structuredClone(schema);
    (withNullableObject.properties as Record<string, unknown>).address = {
      type: ["null", "object"],
    };
    const def = flow();
    step(def, "register").fields.push("address");
    expect(messages(validateFlowDefinition(def, withNullableObject))).toContain(
      'step "register": flow field: not a scalar property, name a nested leaf instead: "address"',
    );
  });

  // An ambiguous union is reported as one even when the property also
  // carries `properties`, because Go reduces the type before it looks for
  // a composite.
  it("reports an ambiguous union on a property that also declares properties", () => {
    const withBoth = structuredClone(schema);
    (withBoth.properties as Record<string, unknown>).address = {
      type: ["string", "number"],
      properties: { street: { type: "string" } },
    };
    const def = flow();
    step(def, "register").fields.push("address");
    expect(messages(validateFlowDefinition(def, withBoth))).toContain(
      'step "register": flow field: unsupported JSON type: [string number]',
    );
  });

  // Segment lookup is an own-property test, mirroring a Go map index.
  // Reaching through the prototype chain would resolve these as schema
  // properties and report nothing.
  it("rejects Object.prototype member names as fields", () => {
    for (const name of ["toString", "valueOf", "constructor"]) {
      const def = flow();
      step(def, "register").fields.push(name);
      expect(messages(validateFlowDefinition(def, schema))).toContain(
        `step "register": flow field: not a property in the user schema: ${JSON.stringify(name)}`,
      );
    }
  });

  it("rejects an inherited member reached through a nested path", () => {
    const withNested = structuredClone(schema);
    (withNested.properties as Record<string, unknown>).address = {
      type: "object",
      properties: { street: { type: "string" } },
    };
    const def = flow();
    step(def, "register").fields.push("address.toString");
    expect(messages(validateFlowDefinition(def, withNested))).toContain(
      'step "register": flow field: not a property in the user schema: "address.toString"',
    );
  });

  // Go accumulates required paths into a set, so a name repeated in
  // `required` reports the missing path once.
  it("reports a repeated required name once", () => {
    const withDuplicate = structuredClone(schema);
    (withDuplicate.properties as Record<string, unknown>).address = {
      type: "object",
      required: ["street"],
      properties: { street: { type: "string" } },
    };
    withDuplicate.required = ["address", "address"];
    const def = flow();
    step(def, "identifier").fields = ["email"];
    step(def, "register").fields = ["email"];
    expect(messages(validateFlowDefinition(def, withDuplicate))).toContain(
      "required fields [address.street] in user schema are missing in the flow definition steps",
    );
  });

  it("rejects a non-password auth-method field", () => {
    const def = flow();
    step(def, "password").fields.push("x-auth-methods#sms");
    expect(messages(validateFlowDefinition(def, schema))).toContain(
      'step "password": unknown field type for "x-auth-methods#sms"',
    );
  });

  it("rejects x-auth-methods#password when the method is disabled", () => {
    const disabled = structuredClone(schema);
    (disabled["x-auth-methods"] as Record<string, { enabled: boolean }>).password!.enabled = false;
    expect(messages(validateFlowDefinition(flow(), disabled))).toContain(
      'step "password": "password" is not an enabled authentication method',
    );
  });

  it("rejects every step offering a passkey action when the schema disables passkey", () => {
    const disabled = structuredClone(schema);
    (disabled["x-auth-methods"] as Record<string, { enabled: boolean }>).passkey!.enabled = false;
    const issues = validateFlowDefinition(passkeyFlow(), disabled);
    const msgs = messages(issues);
    expect(msgs).toContain(
      'step "identifier": action "passkey" offers passkey but "passkey" is not an enabled authentication method',
    );
    expect(msgs).toContain(
      'step "password": action "passkey" offers passkey but "passkey" is not an enabled authentication method',
    );
    expect(msgs).toContain(
      'step "register": action "passkey_register" offers passkey but "passkey" is not an enabled authentication method',
    );
    expect(issues.every((i) => i.rule === "schema/passkey-actions")).toBe(true);
  });

  it("rejects a step offering sso_providers when the schema does not enable sso", () => {
    const def = flow();
    step(def, "identifier").sso_providers = ["google"];
    step(def, "identifier").transitions.sso_authenticated = { target: "done" };

    expect(validateFlowDefinition(def, schema)).toMatchObject([
      {
        rule: "sso/flow-enables-sso",
        severity: "error",
        message:
          'step "identifier": offers sso_providers but "sso" is not an enabled authentication method',
      },
    ]);
    expect(validateFlowDefinition(def, ssoSchema)).toEqual([]);
  });

  it("rejects passkey actions when the schema has no passkey entry", () => {
    const absent = structuredClone(schema);
    delete (absent["x-auth-methods"] as Record<string, unknown>).passkey;
    expect(messages(validateFlowDefinition(passkeyFlow(), absent))).toContain(
      'step "identifier": action "passkey" offers passkey but "passkey" is not an enabled authentication method',
    );
  });

  it("accepts passkey and passkey_register actions when passkey is enabled", () => {
    // The default schema keeps passkey enabled even though the shipped default
    // flow no longer offers it, so a definition that does offer it validates.
    expect(validateFlowDefinition(passkeyFlow(), schema)).toEqual([]);
  });

  it("rejects on_success create_user without an upstream identifier", () => {
    // Minimal register-only flow: the create_user step collects a password
    // but no step on its path collects an identifier-challenge field.
    const def = {
      name: "register-only",
      user_schema: "sch_x",
      purposes: { register: "register-password" },
      steps: [
        {
          name: "register-password",
          fields: ["x-auth-methods#password"],
          actions: [{ name: "submit", kind: "submit", primary: true }],
          on_success: "create_user",
          transitions: { submit: { target: "done" } },
        },
        { name: "done", complete: "show" },
      ],
    };
    const relaxed = structuredClone(schema);
    delete relaxed.required;
    expect(messages(validateFlowDefinition(def, relaxed))).toContain(
      'step "register-password": on_success create_user requires "identifier" to be collected upstream',
    );
  });

  it("skips schema-dependent rules when no schema is provided", () => {
    const def = flow();
    step(def, "register").fields.push("company");
    expect(validateFlowDefinition(def)).toEqual([]);
  });

  it("skips schema-dependent rules while flow-local errors exist", () => {
    const def = flow();
    step(def, "register").fields.push("company");
    step(def, "identifier").transitions.jump = { target: "done" };
    const issues = validateFlowDefinition(def, schema);
    expect(issues.every((i) => i.rule === "steps")).toBe(true);
  });
});

// ── warning: password without identifier ─────────────────────────────────────

describe("warn/password-without-identifier", () => {
  it("warns when the login path collects a password with no identifier upstream", () => {
    const def = flow();
    // Login entry collects the password directly; no email field anywhere
    // on the login path upstream of it.
    def.purposes = { login: "password" };
    def.steps = def.steps.filter((s) => ["password", "done"].includes(s.name));
    const relaxed = structuredClone(schema);
    delete relaxed.required;
    const issues = validateFlowDefinition(def, relaxed);
    expect(errors(issues)).toEqual([]);
    expect(warnings(issues)).toHaveLength(1);
    expect(warnings(issues)[0]?.message).toBe(
      'step "password" collects x-auth-methods#password on the login path but no upstream step collects an identifier field — the engine cannot resolve which user to challenge',
    );
  });

  it("does not warn when an identifier is collected upstream (default flow)", () => {
    expect(warnings(validateFlowDefinition(flow(), schema))).toEqual([]);
  });

  it("warns when only a non-login route into a shared step collects the identifier", () => {
    // The login entry reaches `password` directly (no identifier); only the
    // register chain collects email. An ancestor-set check would see the
    // register-side identifier and stay silent — but the direct login route
    // still cannot resolve which user to challenge.
    const def = {
      name: "login",
      user_schema: "sch_x",
      purposes: { login: "quick", register: "register" },
      steps: [
        {
          name: "quick",
          fields: [],
          actions: [{ name: "go", kind: "navigate", primary: true }],
          transitions: { go: { target: "password" }, user_not_found: { target: "register" } },
        },
        {
          name: "register",
          fields: ["email"],
          actions: [{ name: "submit", kind: "submit", primary: true }],
          transitions: {
            submit: { target: "password" },
            user_already_exists: { target: "password" },
          },
        },
        {
          name: "password",
          fields: ["x-auth-methods#password"],
          actions: [{ name: "submit", kind: "submit", primary: true }],
          transitions: { submit: { target: "done" } },
        },
        { name: "done", complete: "show" },
      ],
    };
    const relaxed = structuredClone(schema);
    delete relaxed.required;
    const issues = validateFlowDefinition(def, relaxed);
    expect(errors(issues)).toEqual([]);
    expect(warnings(issues).map((i) => i.step)).toEqual(["password"]);
  });

  it("does not warn for a password step reached only through a user_already_exists collision", () => {
    const def = {
      name: "login",
      user_schema: "sch_x",
      purposes: { login: "start" },
      steps: [
        {
          name: "start",
          fields: [],
          actions: [{ name: "go", kind: "navigate", primary: true }],
          transitions: { go: { target: "done" }, user_already_exists: { target: "password" } },
        },
        {
          name: "password",
          fields: ["x-auth-methods#password"],
          actions: [{ name: "submit", kind: "submit", primary: true }],
          transitions: { submit: { target: "done" } },
        },
        { name: "done", complete: "show" },
      ],
    };
    const relaxed = structuredClone(schema);
    delete relaxed.required;
    expect(
      warnings(validateFlowDefinition(def, relaxed)).filter(
        (i) => i.rule === "warn/password-without-identifier",
      ),
    ).toEqual([]);
  });
});

// ── warning: login without a credential ──────────────────────────────────────

describe("warn/login-without-credential", () => {
  const credentialWarnings = (issues: FlowValidationIssue[]) =>
    warnings(issues).filter((i) => i.rule === "warn/login-without-credential");

  /** The default flow with its identifier step submitting straight to done. */
  function identifierOnly(): TestFlow {
    const def = flow();
    const identifier = step(def, "identifier");
    identifier.actions = identifier.actions.filter((a) => a.kind === "submit");
    identifier.transitions = { submit: { target: "done" } };
    def.purposes = { login: "identifier" };
    def.steps = def.steps.filter((s) => ["identifier", "done"].includes(s.name));
    return def;
  }

  /** The default schema with no sign-in method, as a forced disable leaves it. */
  function noMethods(): Record<string, unknown> {
    const relaxed = structuredClone(schema);
    relaxed["x-auth-methods"] = { password: { enabled: false }, passkey: { enabled: false } };
    return relaxed;
  }

  it("warns when the identifier step submits straight to done", () => {
    const issues = validateFlowDefinition(identifierOnly(), noMethods());
    expect(errors(issues)).toEqual([]);
    expect(credentialWarnings(issues)).toEqual([
      {
        severity: "warning",
        rule: "warn/login-without-credential",
        step: "done",
        message:
          'step "done" is reached from "identifier" once a user is identified but before a password, passkey or SSO sign-in is verified, so sign-in stops there with att.not_completed: put a step with the x-auth-methods#password field, a passkey action or sso_providers on the way',
      },
    ]);
  });

  it("does not warn for the default flow, which verifies a password", () => {
    expect(credentialWarnings(validateFlowDefinition(flow(), schema))).toEqual([]);
  });

  it("does not warn when a passkey action leads to done", () => {
    const def = identifierOnly();
    const identifier = step(def, "identifier");
    identifier.actions = [
      { name: "submit", kind: "submit", primary: true },
      { name: "passkey", kind: "passkey", primary: false },
    ];
    identifier.transitions = { submit: { target: "verify" }, passkey: { target: "done" } };
    def.steps.splice(1, 0, {
      name: "verify",
      fields: ["x-auth-methods#password"],
      actions: [{ name: "submit", kind: "submit", primary: true }],
      transitions: { submit: { target: "done" } },
    });
    const enabled = structuredClone(schema);
    enabled["x-auth-methods"] = { password: { enabled: true }, passkey: { enabled: true } };
    const issues = validateFlowDefinition(def, enabled);
    expect(errors(issues)).toEqual([]);
    expect(credentialWarnings(issues)).toEqual([]);
  });

  it("does not warn when only an SSO sign-in leads to done", () => {
    const def = flow();
    const identifier = step(def, "identifier");
    identifier.actions = identifier.actions.filter((a) => a.kind === "submit");
    identifier.sso_providers = ["google"];
    identifier.transitions = {
      submit: { target: "password" },
      sso_authenticated: { target: "done" },
    };
    def.purposes = { login: "identifier" };
    def.steps = def.steps.filter((s) => ["identifier", "password", "done"].includes(s.name));
    const issues = validateFlowDefinition(def, ssoSchema);
    expect(errors(issues)).toEqual([]);
    expect(credentialWarnings(issues)).toEqual([]);
  });

  it("warns when a step offering SSO also submits straight to done", () => {
    const def = identifierOnly();
    const identifier = step(def, "identifier");
    identifier.sso_providers = ["google"];
    identifier.transitions.sso_authenticated = { target: "done" };
    const issues = validateFlowDefinition(def, ssoSchema);
    expect(errors(issues)).toEqual([]);
    expect(credentialWarnings(issues).map((i) => i.step)).toEqual(["done"]);
  });

  it("does not warn for a terminal reached only when no user is found", () => {
    const def = flow();
    const identifier = step(def, "identifier");
    identifier.actions = identifier.actions.filter((a) => a.kind === "submit");
    identifier.transitions = {
      submit: { target: "password" },
      user_not_found: { target: "no-account" },
    };
    def.purposes = { login: "identifier" };
    def.steps = [
      ...def.steps.filter((s) => ["identifier", "password", "done"].includes(s.name)),
      { name: "no-account", complete: "show" },
    ];
    const issues = validateFlowDefinition(def, schema);
    expect(errors(issues)).toEqual([]);
    expect(credentialWarnings(issues)).toEqual([]);
  });

  it("warns when a password step navigates away to a route that ends without one", () => {
    const def = flow();
    const identifier = step(def, "identifier");
    identifier.actions = identifier.actions.filter((a) => a.kind === "submit");
    identifier.transitions = { submit: { target: "password" } };
    const password = step(def, "password");
    password.actions.push({ name: "skip", kind: "navigate" });
    password.transitions.skip = { target: "done" };
    def.purposes = { login: "identifier" };
    def.steps = def.steps.filter((s) => ["identifier", "password", "done"].includes(s.name));
    const issues = validateFlowDefinition(def, schema);
    expect(errors(issues)).toEqual([]);
    expect(credentialWarnings(issues).map((i) => i.message)).toEqual([
      'step "done" is reached from "password" once a user is identified but before a password, passkey or SSO sign-in is verified, so sign-in stops there with att.not_completed: put a step with the x-auth-methods#password field, a passkey action or sso_providers on the way',
    ]);
  });

  it("does not warn when an unknown identifier leads on to a step that ends", () => {
    // `user_not_found` switches the attempt to sign-up (applyOutcomeFlip), so
    // the email the next step collects identifies nobody.
    const def = identifierOnly();
    step(def, "identifier").transitions = {
      submit: { target: "password" },
      user_not_found: { target: "retry" },
    };
    def.steps.splice(1, 0, {
      name: "password",
      fields: ["x-auth-methods#password"],
      actions: [{ name: "submit", kind: "submit", primary: true }],
      transitions: { submit: { target: "done" } },
    });
    def.steps.splice(2, 0, {
      name: "retry",
      fields: ["email"],
      actions: [{ name: "submit", kind: "submit", primary: true }],
      transitions: { submit: { target: "done" } },
    });
    const issues = validateFlowDefinition(def, schema);
    expect(errors(issues)).toEqual([]);
    expect(credentialWarnings(issues)).toEqual([]);
  });

  it("does not warn for an information page reached before anyone is identified", () => {
    const def = flow();
    const identifier = step(def, "identifier");
    identifier.actions.push({ name: "help", kind: "navigate" });
    identifier.transitions.help = { target: "help" };
    def.steps.push({ name: "help", complete: "show" });
    const issues = validateFlowDefinition(def, schema);
    expect(errors(issues)).toEqual([]);
    expect(credentialWarnings(issues)).toEqual([]);
  });

  it("does not warn for a sign-up route, which identifies nobody", () => {
    const def = flow();
    step(def, "register").transitions.submit = { target: "done" };
    const issues = validateFlowDefinition(def, schema);
    expect(credentialWarnings(issues)).toEqual([]);
  });

  it("does not run without a login purpose", () => {
    const def = identifierOnly();
    def.purposes = { register: "identifier" };
    expect(credentialWarnings(validateFlowDefinition(def, noMethods()))).toEqual([]);
  });
});

// ── drift audit against the Go source ────────────────────────────────────────

describe("drift audit (Go validator)", () => {
  // The Go module of the server, apps/api in the monorepo. Outside it (the
  // published package's own checkout) there is nothing to audit against, so
  // the suites skip; inside it a Go file that moved or went missing fails
  // them instead of skipping them.
  const goModule = join(dirname(fileURLToPath(import.meta.url)), "../../../..", "apps/api");
  const inMonorepo = existsSync(join(goModule, "go.mod"));
  const goSource = join(goModule, "internal/domain/flow_definition_validator.go");

  const snake = (name: string) => name.replace(/([a-z0-9])([A-Z])/g, "$1_$2").toLowerCase();

  it.skipIf(!inMonorepo)("every goRef function still exists in the Go source", () => {
    const source = readFileSync(goSource, "utf8");
    for (const [rule, { goRef }] of Object.entries(FLOW_VALIDATION_RULES)) {
      if (goRef === null) continue;
      expect(source, `rule ${rule} → Go func ${goRef}`).toMatch(new RegExp(`func ${goRef}\\(`));
    }
  });

  it.skipIf(!inMonorepo)("the Go validator gained no unported functions", () => {
    const source = readFileSync(goSource, "utf8");
    const goFuncs = [...source.matchAll(/^func (\w+)\(/gm)].map((m) => m[1]).sort();
    const ported = Object.values(FLOW_VALIDATION_RULES)
      .map((rule) => rule.goRef)
      .filter((ref) => ref !== null);
    // Traversal/aggregation helpers of already-ported rules, plus the
    // orchestrator itself. NOT a place to park an unported rule: the
    // "still exists" check above is one-directional and can never
    // notice an addition — a new Go rule that stays unported silently
    // reopens the plan-passes/apply-fails gap this port closes. When
    // this test fails on a new function, port the rule (or record a
    // scope cut in validate.ts) before extending the list.
    const helpers = [
      "ValidateFlowDefinition",
      "uniqueNonEmptyFields",
      "bfsReachable",
      "isEscapeNode",
      "reachableSteps",
      "someStepEstablishesKind",
    ];
    expect(goFuncs).toEqual([...ported, ...helpers].sort());
  });

  it.skipIf(!inMonorepo)("shared literals still match the Go source", () => {
    const source = readFileSync(goSource, "utf8");
    for (const outcome of RESERVED_OUTCOMES) {
      expect(source).toContain(`"${outcome}"`);
    }
    // The passkey-action rule's message must stay verbatim-identical.
    expect(source).toContain(
      'offers passkey but "passkey" is not an enabled authentication method',
    );
    // So must the sso_providers rule's.
    expect(source).toContain(
      'offers sso_providers but "sso" is not an enabled authentication method',
    );
  });

  const stateMachineSource = join(goModule, "internal/flowengine/routing.go");

  it.skipIf(!inMonorepo)("the switch outcomes match the engine's applyOutcomeFlip", () => {
    const source = readFileSync(stateMachineSource, "utf8");
    const body = source.match(/func applyOutcomeFlip[\s\S]*?\n}/)?.[0] ?? "";
    // login → user_not_found → register, register → user_already_exists → login.
    expect(body).toMatch(
      /CurrentPurpose == domain\.FlowDefinitionPurposeLogin &&[\s\S]*?domain\.FlowImplicitOutcomeUserNotFound[\s\S]*?CurrentPurpose = domain\.FlowDefinitionPurposeRegister/,
    );
    expect(body).toMatch(
      /CurrentPurpose == domain\.FlowDefinitionPurposeRegister && outcome == domain\.FlowImplicitOutcomeUserAlreadyExists:\s*state\.CurrentPurpose = domain\.FlowDefinitionPurposeLogin/,
    );
    expect(PURPOSE_FLIP_TARGETS).toEqual({
      login: { user_not_found: "register" },
      register: { user_already_exists: "login" },
    });
  });

  const purposesSource = join(goModule, "internal/domain/flow_definition.go");

  it.skipIf(!inMonorepo)("purpose enum matches the Go source exactly", () => {
    const source = readFileSync(purposesSource, "utf8");
    const block =
      source.match(/FlowDefinitionPurposeLogin FlowDefinitionPurpose = iota[\s\S]*?\n\)/)?.[0] ??
      "";
    const goPurposes = [...block.matchAll(/FlowDefinitionPurpose(\w+)/g)].map(([, name]) =>
      snake(name ?? ""),
    );
    // Exact, not subset: a purpose added in Go but missing here makes
    // the port reject a valid flow at plan time.
    expect(goPurposes).toEqual([...FLOW_PURPOSES]);
  });

  it.skipIf(!inMonorepo)("action kinds match the Go enum exactly", () => {
    const source = readFileSync(purposesSource, "utf8");
    const block = source.match(/FlowActionKindUnset FlowActionKind = iota[\s\S]*?\n\)/)?.[0] ?? "";
    const goKinds = [
      ...block.matchAll(/^\s*FlowActionKind(\w+)(?: FlowActionKind = iota)?$/gm),
    ].map(([, name]) => snake(name ?? ""));
    // unset and back are rejected by the steps rule; the rest is
    // DECLARABLE_ACTION_KINDS in validate.ts — keep the two in sync.
    expect(goKinds).toEqual([
      "unset",
      "submit",
      "passkey",
      "passkey_register",
      "navigate",
      "back",
      "email_code",
      "totp",
    ]);
  });

  const onSuccessSource = join(goModule, "internal/domain/flow_on_success.go");

  it.skipIf(!inMonorepo)("on_success manifests match the Go source exactly", () => {
    const source = readFileSync(onSuccessSource, "utf8");
    const body = source.match(/var flowOnSuccessSpecs = [\s\S]*?\n}/)?.[0] ?? "";
    const cases = [...body.matchAll(/^\tFlowOnSuccess(\w+): \{([\s\S]*?)^\t\},$/gm)]
      .filter(([, , spec]) => spec?.includes("Manifest:"))
      .map(([, name]) => snake(name ?? ""));
    // Mirrors ON_SUCCESS_MANIFESTS in validate.ts (keys and kinds): an
    // on_success gaining a manifest in Go without a port here skips its
    // collected-upstream check at plan time.
    expect(cases).toEqual(["create_user", "set_password"]);
    expect(body).toContain("FlowFieldChallengeIdentifier, FlowFieldChallengePassword");
  });
});

describe("the rule id type names", () => {
  it("keeps the old name for a flow rule id as an alias of the new one", () => {
    const rule: FlowValidationRuleId = "step-names";

    expect(Object.keys(FLOW_VALIDATION_RULES)).toContain(rule);
  });
});
