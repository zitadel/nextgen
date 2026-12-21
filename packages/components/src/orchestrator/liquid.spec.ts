import { describe, expect, it, vi } from "vitest";

import { createLiquidEngine, localiseFlowErrorKeys, stepTexts } from "./liquid.js";
import { en as fullLocale } from "./locales/en.js";
import { builtinLocales } from "../locales.js";
import { mandatoryGatesMarkerComment } from "./mandatory-gates.js";
import { TEMPLATE_NAMES } from "./template-names.js";

/**
 * Convert author-friendly `{ name: {...}, ... }` dicts into the wire-shape
 * `[{ name, ... }, ...]` array. Keeps each test's context authoring concise
 * while matching the runtime contract.
 */
function toArray<T extends object>(entries: Record<string, T>): ({ name: string } & T)[] {
  return Object.entries(entries).map(([name, body]) => ({ name, ...body }));
}

const locale: Record<string, string> = {
  "identifier.title": "Sign in",
  "identifier.field.email": "Work email",
  "identifier.field.email.placeholder": "you@company.com",
  "password.title": "Sign in",
  "passkey-upsell.title": "Sign in faster next time",
  "passkey-upsell.description.line1": "No password needed ever again.",
  "passkey-upsell.description.line2": "Sign in with Face ID, Touch ID, or PIN.",
  "passkey-upsell.action.setup": "Set up passkey",
  "complete.title": "You're signed in as",
  "submit.continue": "Continue",
};

/**
 * The full dictionary, plus each text the given error keys put in a banner mapped to itself. The
 * default template looks an already localized heading and body up again, so a dictionary without
 * these entries would report the texts as missing keys.
 */
function withAlertTexts(errorKeys: readonly string[]): Record<string, string> {
  const texts = errorKeys.flatMap((key) => {
    return [fullLocale[`${key}.title`], fullLocale[`${key}.body`]].filter(
      (text): text is string => text !== undefined,
    );
  });
  return { ...fullLocale, ...Object.fromEntries(texts.map((text) => [text, text])) };
}

describe("LiquidJS engine", () => {
  it("auto-escapes {{ }} output by default", async () => {
    const engine = await createLiquidEngine({ locale });
    const result = engine.parseAndRenderSync("<p>{{ value }}</p>", {
      value: "<img src=x onerror=alert(1)>",
    });
    expect(result).toBe("<p>&lt;img src=x onerror=alert(1)&gt;</p>");
  });

  it("the | t filter resolves text_key strings", async () => {
    const engine = await createLiquidEngine({ locale });
    const result = engine.parseAndRenderSync("{{ key | t }}", { key: "identifier.title" });
    expect(result).toBe("Sign in");
  });

  it("the | t filter names the consent step's client, whatever argument the template passes", async () => {
    const engine = await createLiquidEngine({
      locale: { ...locale, "consent.title": "Authorize {client}", "password.title": "Hi {0}" },
    });
    const title = "{{ key | t: identity.display_name }}";
    const consent = { client: { name: "Acme <Reports>" } };

    // A template written before the consent step greets the visitor in every title.
    expect(
      engine.parseAndRenderSync(title, {
        key: "consent.title",
        identity: { display_name: "Alice" },
        consent,
      }),
    ).toBe("Authorize Acme &lt;Reports&gt;");
    // Every other text keeps its positional argument.
    expect(
      engine.parseAndRenderSync(title, {
        key: "password.title",
        identity: { display_name: "Alice" },
        consent,
      }),
    ).toBe("Hi Alice");
    // On a step that asks for no consent the placeholder is nobody's to fill.
    expect(engine.parseAndRenderSync(title, { key: "consent.title", consent: null })).toBe(
      "Authorize {client}",
    );
    // A client cannot name itself into another placeholder.
    expect(
      engine.parseAndRenderSync(title, {
        key: "consent.title",
        identity: { display_name: "Alice" },
        consent: { client: { name: "{0}" } },
      }),
    ).toBe("Authorize {0}");
  });

  it("the | t filter names the client the flow answers, on a step that asks for no consent", async () => {
    const engine = await createLiquidEngine({
      locale: { ...locale, "identifier.description.client": "to continue to {client}" },
    });
    const subtitle = "{{ key | t: identity.display_name }}";
    const key = "identifier.description.client";

    expect(
      engine.parseAndRenderSync(subtitle, {
        key,
        consent: null,
        client: { name: "Acme <Reports>" },
      }),
    ).toBe("to continue to Acme &lt;Reports&gt;");
    // The consent step's own client is the one it names.
    expect(
      engine.parseAndRenderSync(subtitle, {
        key,
        consent: { client: { name: "Acme Reports" } },
        client: { name: "Another name" },
      }),
    ).toBe("to continue to Acme Reports");
    // A name is text, not a replacement pattern.
    expect(
      engine.parseAndRenderSync(subtitle, { key, consent: null, client: { name: "Cash$$ & $&" } }),
    ).toBe("to continue to Cash$$ &amp; $&amp;");
    // A flow that answers no client has nobody to name.
    expect(engine.parseAndRenderSync(subtitle, { key, consent: null, client: null })).toBe(
      "to continue to {client}",
    );
  });

  it("consentChoices words and groups each scope, as the server ticks it", async () => {
    const engine = await createLiquidEngine({
      locale: {
        ...locale,
        "consent.scope.user.read": "Read users",
        "consent.group.user": "People",
      },
    });
    const render = (scopes: unknown) =>
      JSON.parse(
        engine
          .parseAndRenderSync("{{ scopes | consentChoices | json }}", { scopes })
          .replaceAll("&#34;", '"'),
      ) as unknown;

    expect(
      render([
        {
          name: "user.read",
          text_key: "consent.scope.user.read",
          group: "user",
          access: "read",
          selected: true,
        },
        {
          name: "team_membership.delete",
          text_key: "consent.scope.team_membership.delete",
          group: "team_membership",
          access: "delete",
          selected: false,
        },
      ]),
    ).toEqual([
      {
        name: "user.read",
        label: "Read users",
        group: "user",
        group_label: "People",
        access: "read",
        selected: true,
      },
      {
        name: "team_membership.delete",
        label: "team_membership.delete",
        group: "team_membership",
        group_label: "team membership",
        access: "delete",
        selected: false,
      },
    ]);
    expect(render(undefined)).toEqual([]);
  });

  it("consentScopes words each scope, or shows the scope the locale has no line for", async () => {
    const engine = await createLiquidEngine({
      locale: { ...locale, "consent.scope.user.read": "Read users" },
    });
    const render = (scopes: unknown) =>
      JSON.parse(
        engine
          .parseAndRenderSync("{{ scopes | consentScopes | json }}", { scopes })
          .replaceAll("&#34;", '"'),
      ) as unknown;

    expect(
      render([
        { name: "user.read", text_key: "consent.scope.user.read" },
        { name: "project.read", text_key: "consent.scope.project.read" },
      ]),
    ).toEqual(["Read users", "project.read"]);
    expect(render(undefined)).toEqual([]);
    expect(render([{ name: "", text_key: "" }])).toEqual([]);
  });

  it("the | t filter falls through to the raw key when missing", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      const engine = await createLiquidEngine({ locale });
      const result = engine.parseAndRenderSync("{{ key | t }}", { key: "unknown.key" });
      expect(result).toBe("unknown.key");
      expect(warn).toHaveBeenCalledWith(
        '[zitadel-login] missing text key "unknown.key" — rendering the raw key',
      );
    } finally {
      warn.mockRestore();
    }
  });

  it("warns once per missing key, and never for fallback-served or empty keys", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      const engine = await createLiquidEngine({
        locale: { ...locale, "action.back": "Back", "identifier.description": "Email" },
      });
      // Raw-key miss: warns on first render only.
      engine.parseAndRenderSync("{{ key | t }}", { key: "unknown.key" });
      engine.parseAndRenderSync("{{ key | t }}", { key: "unknown.key" });
      expect(warn).toHaveBeenCalledTimes(1);
      expect(warn).toHaveBeenCalledWith(
        '[zitadel-login] missing text key "unknown.key" — rendering the raw key',
      );
      // Served by the injected-key and field-label fallbacks: no warning.
      engine.parseAndRenderSync("{{ key | t }}", { key: "custom-step.action.back" });
      engine.parseAndRenderSync("{{ key | t }}", { key: "register.field.givenName" });
      engine.parseAndRenderSync("{{ key | t }}", { key: "identifier.description.sso" });
      // Undefined text_key stringifies to "": no warning.
      engine.parseAndRenderSync("{{ key | t }}", { key: undefined });
      expect(warn).toHaveBeenCalledTimes(1);
    } finally {
      warn.mockRestore();
    }
  });

  it("the | t filter falls back to the generic action.back for custom step names", async () => {
    // The engine injects `<step>.action.back` from tenant-chosen step names
    // (flow_state_machine.go buildStep) — no dictionary can enumerate them.
    const engine = await createLiquidEngine({ locale: { ...locale, "action.back": "Back" } });
    const result = engine.parseAndRenderSync("{{ key | t }}", {
      key: "passkey-first.action.back",
    });
    expect(result).toBe("Back");
  });

  it("a step-specific action.back key wins over the generic fallback", async () => {
    const engine = await createLiquidEngine({
      locale: { ...locale, "action.back": "Back", "recover.action.back": "Back to sign in" },
    });
    const result = engine.parseAndRenderSync("{{ key | t }}", { key: "recover.action.back" });
    expect(result).toBe("Back to sign in");
  });

  it("action.back keys still fall through to the raw key when no generic exists", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      const engine = await createLiquidEngine({ locale });
      const result = engine.parseAndRenderSync("{{ key | t }}", { key: "custom.action.back" });
      expect(result).toBe("custom.action.back");
      expect(warn).toHaveBeenCalledWith(
        '[zitadel-login] missing text key "custom.action.back" — rendering the raw key',
      );
    } finally {
      warn.mockRestore();
    }
  });

  it("the | t filter falls back from a step's SSO description to its plain one", async () => {
    // The engine asks for `<step>.description.sso` once the step offers providers
    // (flow_state_machine.go buildStep); only some steps need their own wording.
    const engine = await createLiquidEngine({
      locale: { ...locale, "identifier.description": "Email" },
    });
    const result = engine.parseAndRenderSync("{{ key | t }}", {
      key: "identifier.description.sso",
    });
    expect(result).toBe("Email");
  });

  it("the | t filter falls back from a step's passkey description to its plain one", async () => {
    const engine = await createLiquidEngine({
      locale: { ...locale, "signin.description": "Sign in" },
    });
    const result = engine.parseAndRenderSync("{{ key | t }}", {
      key: "signin.description.passkey",
    });
    expect(result).toBe("Sign in");
  });

  it("a step's own SSO description wins over its plain one", async () => {
    const engine = await createLiquidEngine({
      locale: {
        ...locale,
        "password.description": "Password",
        "password.description.sso": "Password or provider",
      },
    });
    const result = engine.parseAndRenderSync("{{ key | t }}", { key: "password.description.sso" });
    expect(result).toBe("Password or provider");
  });

  it("an SSO description with no plain one shows the plain key, which is the one to add", async () => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      const engine = await createLiquidEngine({ locale });
      const result = engine.parseAndRenderSync("{{ key | t }}", { key: "custom.description.sso" });
      expect(result).toBe("custom.description");
      expect(warn).toHaveBeenCalledWith(
        '[zitadel-login] missing text key "custom.description" — rendering the raw key',
      );
    } finally {
      warn.mockRestore();
    }
  });

  it.each(Object.entries(builtinLocales))(
    "the builtin %s password step has its own wording when it offers providers",
    (_lang, dictionary) => {
      expect(dictionary["password.description.sso"]).not.toBe(dictionary["password.description"]);
    },
  );

  it("the builtin locales ship the generic action.back", () => {
    expect(fullLocale["action.back"]).toBe("Back");
  });

  it("the | t filter humanises uncatalogued field-label keys", async () => {
    // Custom schema properties (`department`, `dateOfBirth`) produce
    // `<step>.field.<name>` label keys no catalog can enumerate — the
    // form must not render the raw key.
    const engine = await createLiquidEngine({ locale });
    expect(engine.parseAndRenderSync("{{ key | t }}", { key: "register.field.department" })).toBe(
      "Department",
    );
    expect(engine.parseAndRenderSync("{{ key | t }}", { key: "register.field.dateOfBirth" })).toBe(
      "Date of birth",
    );
    expect(
      engine.parseAndRenderSync("{{ key | t }}", { key: "register.field.emergency_contact" }),
    ).toBe("Emergency contact");
  });

  it("a catalogued field-label key wins over the humanised fallback", async () => {
    const engine = await createLiquidEngine({
      locale: { ...locale, "register.field.department": "Team" },
    });
    const result = engine.parseAndRenderSync("{{ key | t }}", {
      key: "register.field.department",
    });
    expect(result).toBe("Team");
  });

  it("splits on the last .field. for step names that contain the marker", async () => {
    // Step names are tenant-chosen: "signup.field.v2" is a legal step
    // name, and the property name always follows the final ".field.".
    const engine = await createLiquidEngine({ locale });
    const result = engine.parseAndRenderSync("{{ key | t }}", {
      key: "signup.field.v2.field.department",
    });
    expect(result).toBe("Department");
  });

  it("field sub-keys (placeholder/help) do not take the humanised fallback", async () => {
    // `.placeholder`/`.help` resolve through their own filters, which stay
    // empty on a miss; `| t` keeps returning the raw key for them.
    const warn = vi.spyOn(console, "warn").mockImplementation(() => undefined);
    try {
      const engine = await createLiquidEngine({ locale });
      const result = engine.parseAndRenderSync("{{ key | t }}", {
        key: "register.field.department.placeholder",
      });
      expect(result).toBe("register.field.department.placeholder");
      expect(warn).toHaveBeenCalledWith(
        '[zitadel-login] missing text key "register.field.department.placeholder" — rendering the raw key',
      );
    } finally {
      warn.mockRestore();
    }
  });

  it("fieldPlaceholder resolves sibling keys", async () => {
    const engine = await createLiquidEngine({ locale });
    const result = engine.parseAndRenderSync(
      `{{ "identifier.field.email" | fieldPlaceholder }}`,
      {},
    );
    expect(result).toBe("you@company.com");
  });

  it("fieldPlaceholder returns empty when undefined", async () => {
    const engine = await createLiquidEngine({ locale });
    const result = engine.parseAndRenderSync(`{{ "password.title" | fieldPlaceholder }}`, {});
    expect(result).toBe("");
  });

  it("the | raw filter is overridden to escape", async () => {
    const engine = await createLiquidEngine({ locale });
    const result = engine.parseAndRenderSync("<p>{{ value | raw }}</p>", {
      value: "<script>alert(1)</script>",
    });
    expect(result).not.toContain("<script>");
    expect(result).toContain("&lt;script&gt;");
  });

  it("emits the mandatory_gates marker comment", async () => {
    const engine = await createLiquidEngine({ locale });
    const result = engine.parseAndRenderSync("{% mandatory_gates %}", {});
    expect(result).toBe(mandatoryGatesMarkerComment);
  });

  it("renders the bundled default template through the auth-form partial", async () => {
    const engine = await createLiquidEngine({ locale });
    const f = toArray({
      identifier: { type: "email", text_key: "identifier.title", required: true },
    });
    const a = toArray({ submit: { text_key: "submit.continue", primary: true } });
    const context = {
      step: { name: "identifier", type: "identifier", texts: { title_key: "identifier.title" } },
      fields: f,
      actions: a,
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("<zl-page-shell");
    expect(result).toContain("<zl-card");
    expect(result).toContain("<zl-field");
    expect(result).toContain('data-testid="zitadel-field-identifier"');
    expect(result).toContain("<zl-button");
    expect(result).toContain('data-testid="zitadel-action-submit"');
    expect(result).toContain('hierarchy="primary"');
    expect(result).toContain(mandatoryGatesMarkerComment);
  });

  it("normalises auth-method credential names in testids but not in name", async () => {
    // The real flow engine names the credential field
    // `x-auth-methods#password`; the documented hook is method-named.
    const engine = await createLiquidEngine({ locale });
    const f = toArray({
      "x-auth-methods#password": {
        type: "password",
        text_key: "password.field.password",
        required: true,
      },
    });
    const a = toArray({ submit: { text_key: "submit.continue", primary: true } });
    const context = {
      step: { name: "password", type: "password", texts: { title_key: "password.title" } },
      fields: f,
      actions: a,
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain('data-testid="zitadel-field-password"');
    expect(result).not.toContain('data-testid="zitadel-field-x-auth-methods#password"');
    expect(result).toContain('name="x-auth-methods#password"');
  });

  it("renders step title from locale via default template", async () => {
    const engine = await createLiquidEngine({ locale });
    const a = toArray({ submit: { text_key: "submit.continue", primary: true } });
    const context = {
      step: { name: "password", texts: { title_key: "password.title" } },
      fields: [],
      actions: a,
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: { display_name: "Alice" },
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("Sign in");
  });

  it("renders passkey upsell: card, primary + secondary CTAs", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const a = toArray({
      setup: { text_key: "passkey-upsell.action.setup", primary: true },
      skip: { text_key: "passkey-upsell.action.skip" },
    });
    const context = {
      step: { name: "passkey-upsell", texts: { title_key: "passkey-upsell.title" } },
      fields: [],
      actions: a,
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("Sign in faster next time");
    expect(result).toContain('action="setup"');
    expect(result).toContain('action="skip"');
    expect(result).toContain('hierarchy="primary"');
    expect(result).toContain('hierarchy="secondary"');
    expect(result).not.toContain("<zl-field");
  });

  it("renders passkey upsell setup error: form-level alert, retry allowed", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const a = toArray({
      setup: { text_key: "passkey-upsell.action.setup", primary: true },
      skip: { text_key: "passkey-upsell.action.skip" },
    });
    const context = {
      step: { name: "passkey-upsell", texts: { title_key: "passkey-upsell.title" } },
      fields: [],
      actions: a,
      branding: {},
      loading: false,
      errors: [{ text_key: "error.passkey_cancelled" }],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("<zl-alert data-zl-step-error");
    expect(result).toContain("Passkey authentication failed.");
    expect(result).toContain('action="setup"');
    expect(result).not.toContain("invalid");
  });

  it("opens the card with a notice, as information rather than an error", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const context = {
      step: { name: "register", texts: { title_key: "register.title" } },
      fields: [],
      actions: toArray({ submit: { text_key: "register.action.password", primary: true } }),
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      // <zitadel-login> lifts the step's `notice` into `messages`.
      messages: [{ level: "info", text_key: "notice.user_not_found" }],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain('<zl-alert severity="info" data-zl-step-message>');
    expect(result).toContain("We couldn&#39;t find an account for that email");
    expect(result.indexOf("data-zl-step-message")).toBeLessThan(result.indexOf('action="submit"'));
    expect(result).not.toContain("data-zl-step-error");
  });

  it("renders the engine's passkey proof rejection as a localized alert", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const a = toArray({
      submit: { text_key: "identifier.action.continue", primary: true },
    });
    const context = {
      step: { name: "identifier", texts: { title_key: "identifier.title" } },
      fields: [],
      actions: a,
      branding: {},
      loading: false,
      // The state machine re-renders the step with this key when the server
      // rejects a passkey assertion (flow_state_machine.go processPasskey).
      errors: [{ text_key: "error.passkey_invalid" }],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("<zl-alert data-zl-step-error");
    expect(result).toContain("This passkey could not be verified");
    expect(result).not.toContain("error.passkey_invalid");
  });

  it("renders the engine's passkey registration rejection as a localized alert", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const a = toArray({
      setup: { text_key: "passkey-upsell.action.setup", primary: true },
      skip: { text_key: "passkey-upsell.action.skip" },
    });
    const context = {
      step: { name: "passkey-upsell", texts: { title_key: "passkey-upsell.title" } },
      fields: [],
      actions: a,
      branding: {},
      loading: false,
      // The state machine re-renders the step with this key when the server
      // rejects a registration attestation (flow_state_machine.go processPasskey).
      errors: [{ text_key: "error.passkey_registration_invalid" }],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("<zl-alert data-zl-step-error");
    expect(result).toContain("The new passkey could not be verified");
    expect(result).not.toContain("error.passkey_registration_invalid");
  });

  it("renders passkey registration challenges with registration ceremony", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const context = {
      step: { name: "passkey-enroll", texts: { title_key: "passkey-enroll.title" } },
      fields: [],
      actions: [],
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
      challenge: {
        method: "passkey_register",
        challenge_id: "reg-1",
        options: {
          challenge: "AAAA",
          rp: { id: "example.com", name: "example.com" },
          user: { id: "dXNlci0x", name: "alice@example.com", displayName: "Alice" },
          pubKeyCredParams: [{ type: "public-key", alg: -7 }],
        },
      },
    };

    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("<zl-passkey");
    expect(result).toContain('ceremony="register"');
    expect(result).toContain('method="passkey_register"');
    expect(result).toContain('challenge-id="reg-1"');
  });

  it("keeps legacy passkey registration challenges working when options.user is present", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const context = {
      step: { name: "passkey-enroll", texts: { title_key: "passkey-enroll.title" } },
      fields: [],
      actions: [],
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
      challenge: {
        method: "passkey",
        challenge_id: "reg-1",
        options: {
          user: { id: "dXNlci0x", name: "alice@example.com", displayName: "Alice" },
        },
      },
    };

    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain('ceremony="register"');
    expect(result).toContain('method="passkey_register"');
  });

  it("renders the signed-in screen when the step is the signed-in confirmation", async () => {
    const engine = await createLiquidEngine({ locale });
    const context = {
      step: { name: "signed-in", texts: { title_key: "complete.title" } },
      fields: [],
      actions: [],
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: { display_name: "Alice", email_address: "alice@acme.com" },
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("zl-card-title");
  });

  // A template-capability test, not the default flow: the default flow splits
  // email and credential across two steps. The template must still render
  // whatever field set a tenant's flow definition declares on one step,
  // including an email+password pair.
  it("renders an email+password step on one card: autocomplete, forgot link, sign-in CTA", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const f = toArray({
      email: {
        type: "email",
        text_key: "identifier.field.email",
        autocomplete: "username",
        required: true,
      },
      password: {
        type: "password",
        text_key: "identifier.field.password",
        autocomplete: "current-password",
        required: true,
      },
    });
    const a = toArray({
      submit: { text_key: "submit.signin", primary: true },
      passkey: { text_key: "identifier.action.passkey" },
      register: { text_key: "identifier.action.register.link" },
      recover: { text_key: "action.forgot_password" },
    });
    const context = {
      step: { name: "identifier", texts: { title_key: "identifier.title" } },
      fields: f,
      actions: a,
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain('autocomplete="username"');
    expect(result).toContain('autocomplete="current-password"');
    expect(result).toContain('forgot-password-action="recover"');
    expect(result).toContain("forgot-password-href");
    expect(result).not.toContain('class="zl-card-forgot"');
    expect(result).toContain('label="Sign in"');
    expect(result).not.toContain('label="Continue"');
    const passkeyButtons =
      result.match(/<zl-button[^>]*data-testid="zitadel-action-passkey"[^>]*>/g) ?? [];
    expect(passkeyButtons).toHaveLength(1);
    expect(passkeyButtons[0]).toContain('hierarchy="secondary"');
  });

  it("renders a primary passkey action as exactly one button (passkey-first flow)", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const a = toArray({
      passkey: { text_key: "identifier.action.passkey", primary: true },
      register: { text_key: "identifier.action.register.link" },
    });
    const context = {
      step: { name: "identifier", texts: { title_key: "identifier.title" } },
      fields: [],
      actions: a,
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    const passkeyButtons =
      result.match(/<zl-button[^>]*data-testid="zitadel-action-passkey"[^>]*>/g) ?? [];
    expect(passkeyButtons).toHaveLength(1);
    expect(passkeyButtons[0]).toContain('hierarchy="primary"');
    expect(result).not.toContain('hierarchy="secondary"');
  });

  it("hides the primary passkey button while an auto-issued challenge is mounted", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const a = toArray({
      passkey: { text_key: "password.action.passkey", primary: true },
      back: { text_key: "password.action.back", kind: "back" },
    });
    const context = {
      step: {
        name: "password",
        texts: { title_key: "password.title", description_key: "password.description.passkey" },
      },
      fields: [],
      actions: a,
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
      challenge: {
        method: "passkey",
        challenge_id: "ch-auto",
        options: { challenge: "AAAA", rpId: "localhost" },
      },
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("<zl-passkey");
    expect(result).toContain('challenge-id="ch-auto"');
    expect(result).not.toContain('data-testid="zitadel-action-passkey"');
  });

  it("renders sign-in wrong credentials: inline password error, no form alert", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const f = toArray({
      email: {
        type: "email",
        text_key: "identifier.field.email",
        autocomplete: "username",
        required: true,
      },
      password: {
        type: "password",
        text_key: "identifier.field.password",
        autocomplete: "current-password",
        required: true,
      },
    });
    const a = toArray({
      submit: { text_key: "submit.signin", primary: true },
      recover: { text_key: "action.forgot_password" },
    });
    const context = {
      step: { name: "identifier", texts: { title_key: "identifier.title" } },
      fields: f,
      actions: a,
      branding: {},
      loading: false,
      errors: [{ field: "password", text_key: "error.invalid_credentials" }],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("Wrong password.");
    expect(result).toContain('name="password"');
    expect(result).toContain("invalid");
    expect(result).not.toContain("<zl-alert data-zl-step-error");
  });

  it("renders sign-in server error: heading + body alert, fields unchanged", async () => {
    const engine = await createLiquidEngine({ locale: withAlertTexts(["error.sign_in_server"]) });
    const f = toArray({
      email: {
        type: "email",
        text_key: "identifier.field.email",
        autocomplete: "username",
        required: true,
      },
      password: {
        type: "password",
        text_key: "identifier.field.password",
        autocomplete: "current-password",
        required: true,
      },
    });
    const a = toArray({
      submit: { text_key: "submit.signin", primary: true },
      recover: { text_key: "action.forgot_password" },
    });
    const context = {
      step: { name: "identifier", texts: { title_key: "identifier.title" } },
      fields: f,
      actions: a,
      branding: {},
      loading: false,
      errors: [{ text_key: "error.sign_in_server" }],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain('heading="We couldn&#39;t complete your sign in."');
    expect(result).toContain("Please try again in a few minutes");
    expect(result).toContain('autocomplete="username"');
    expect(result).toContain('autocomplete="current-password"');
    expect(result).not.toContain("Wrong password.");
  });

  it("renders sign-up field annotations: autocomplete, help, inline email error", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const f = toArray({
      email: {
        type: "email",
        text_key: "register.field.email",
        autocomplete: "username",
        required: true,
      },
      password: {
        type: "password",
        text_key: "register.field.password",
        autocomplete: "new-password",
        required: true,
      },
      dateOfBirth: { type: "date", text_key: "register.field.dateOfBirth", required: true },
    });
    const a = toArray({
      submit: { text_key: "register.action.submit", primary: true },
    });
    const context = {
      step: { name: "register", texts: { title_key: "register.title" } },
      fields: f,
      actions: a,
      branding: {},
      loading: false,
      errors: [{ field: "email", text_key: "error.email_exists" }],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain('autocomplete="username"');
    expect(result).toContain('autocomplete="new-password"');
    // No static password complexity copy or YYYY-MM-DD date hint: a password
    // hint comes only from the field's own `validation.min_length`, which this
    // field lacks, and native <input type="date"> handles its own localized
    // format.
    expect(result).not.toContain("At least 8 characters");
    expect(result).not.toContain('placeholder="YYYY-MM-DD"');
    expect(result).not.toContain("Use YYYY-MM-DD.");
    expect(result).toContain("An account with this email already exists");
    expect(result).not.toContain("forgot-password-href");
    expect(result).not.toContain("<zl-alert data-zl-step-error");
    expect(result).not.toContain("forgot-password-href");
    expect(result).not.toContain('data-action="sign_in"');
    expect(result).not.toContain('class="zl-card-nav"');
    expect(result).toContain('label="Sign up"');
    expect(result).not.toContain("compact");
  });

  it("fieldRuleHint names the minimum length of a password the user chooses", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const result = engine.parseAndRenderSync('{{ "" | fieldRuleHint: f }}', {
      f: { type: "password", validation: { min_length: 15, max_length: 64 } },
    });
    expect(result).toBe("At least 15 characters.");
  });

  it("fieldRuleHint keeps the help text it is given", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const result = engine.parseAndRenderSync('{{ "Use a passphrase." | fieldRuleHint: f }}', {
      f: { type: "password", validation: { min_length: 15 } },
    });
    expect(result).toBe("Use a passphrase.");
  });

  it("fieldRuleHint says singular for a minimum of one", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale, language: "en" });
    expect(
      engine.parseAndRenderSync('{{ "" | fieldRuleHint: f }}', {
        f: { type: "password", validation: { min_length: 1 } },
      }),
    ).toBe("At least 1 character.");
  });

  it.each([
    ["a password with no minimum", { type: "password", validation: { max_length: 64 } }],
    ["a password with a zero minimum", { type: "password", validation: { min_length: 0 } }],
    ["a field that is not a password", { type: "text", validation: { min_length: 3 } }],
    ["a field with no validation", { type: "password" }],
  ])("fieldRuleHint says nothing for %s", async (_name, f) => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    expect(engine.parseAndRenderSync('{{ "" | fieldRuleHint: f }}', { f })).toBe("");
  });

  describe("a password the user chooses, on the default template", () => {
    const renderRegisterPassword = async (
      locale: Record<string, string>,
      errors: Array<Record<string, string>> = [],
    ) => {
      const engine = await createLiquidEngine({ locale });
      const f = toArray({
        "x-auth-methods#password": {
          type: "password",
          text_key: "register-password.field.password",
          autocomplete: "new-password",
          required: true,
          validation: { min_length: 15, max_length: 64 },
        },
      });
      const a = toArray({ submit: { text_key: "register-password.action.submit", primary: true } });
      return engine.renderFileSync(TEMPLATE_NAMES.default, {
        step: { name: "register-password", texts: { title_key: "register-password.title" } },
        fields: f,
        actions: a,
        branding: {},
        loading: false,
        errors,
        gates: {},
        sso_providers: [],
        messages: [],
        identity: null,
      });
    };

    it("shows its minimum length under the field before anything is typed", async () => {
      expect(await renderRegisterPassword(fullLocale)).toContain(
        '<span slot="help">At least 15 characters.</span>',
      );
    });

    it("keeps the help text beside an error, for the field to show once the error clears", async () => {
      const result = await renderRegisterPassword(fullLocale, [
        { field: "x-auth-methods#password", message: "Password must be at least 15 characters." },
      ]);
      expect(result).toContain('error="Password must be at least 15 characters."');
      expect(result).toContain('slot="help"');
    });

    it("shows the field's own help text instead, when the locale has one", async () => {
      const result = await renderRegisterPassword({
        ...fullLocale,
        "register-password.field.password.help": "Use a long passphrase.",
      });
      expect(result).toContain('<span slot="help">Use a long passphrase.</span>');
      expect(result).not.toContain("At least 15 characters.");
    });
  });

  it("renders the default template when the API returns a terminal step (complete: show)", async () => {
    const engine = await createLiquidEngine({ locale });
    const context = {
      step: { name: "done", complete: "show", texts: { title_key: "complete.title" } },
      fields: [],
      actions: [],
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [],
      messages: [],
      identity: { email_address: "qwertz@acme.com" },
    };
    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);
    expect(result).toContain("zl-card-title");
  });
});

describe("stepTexts", () => {
  const locale = {
    "identifier.description": "Enter your email to continue",
    "identifier.description.client": "to continue to {client}",
    "identifier.description.custom_identifier": "Enter your details to continue",
    "password.description": "Enter your password",
  };
  const texts = { texts: locale, isHidden: () => false };
  const email = [
    { name: "email", type: "email", text_key: "identifier.field.email", autocomplete: "username" },
  ] as const;
  const employeeNumber = [
    { name: "number", type: "text", text_key: "identifier.field.number", autocomplete: "username" },
  ] as const;

  it("describes a step by the application, in a flow that answers a client", () => {
    for (const description_key of ["identifier.description", "identifier.description.sso"]) {
      expect(stepTexts({ description_key }, email, texts, true).description_key).toBe(
        "identifier.description.client",
      );
    }
  });

  it("puts the application before the wording for an identifier that is not an email", () => {
    const description_key = "identifier.description";

    expect(stepTexts({ description_key }, employeeNumber, texts, true).description_key).toBe(
      "identifier.description.client",
    );
    expect(stepTexts({ description_key }, employeeNumber, texts).description_key).toBe(
      "identifier.description.custom_identifier",
    );
  });

  it("keeps the step's own description where the locale names no application for it", () => {
    expect(
      stepTexts({ description_key: "password.description" }, [], texts, true).description_key,
    ).toBe("password.description");
    expect(
      stepTexts({ description_key: "identifier.description" }, email, texts).description_key,
    ).toBe("identifier.description");
  });

  it("keeps the step's own description where the app hid the application's", () => {
    const hidden = { texts: locale, isHidden: (key: string) => key.endsWith(".client") };

    expect(
      stepTexts({ description_key: "identifier.description" }, email, hidden, true).description_key,
    ).toBe("identifier.description");
  });
});

describe("provider names are server data", () => {
  // The provider list rides in a single-quoted attribute, and a connection
  // may legitimately be named `O'Reilly`. The JSON filter does not escape
  // apostrophes, so what keeps the attribute intact is the engine's
  // `outputEscape: "escape"` — a single global option. This pins it: flip it
  // off and the attribute closes early and the list is corrupt.
  it("escapes an apostrophe in a provider name rather than closing the attribute", async () => {
    const engine = await createLiquidEngine({ locale: fullLocale });
    const context = {
      step: { name: "identifier", type: "identifier", texts: { title_key: "identifier.title" } },
      fields: [],
      actions: [],
      branding: {},
      loading: false,
      errors: [],
      gates: {},
      sso_providers: [{ id: "oreilly", name: "O'Reilly", template: "oidc" }],
      messages: [],
      identity: null,
    };

    const result = engine.renderFileSync(TEMPLATE_NAMES.default, context);

    const attribute = /providers='([^']*)'/.exec(result);
    expect(attribute, "the providers attribute closed early").not.toBeNull();
    expect(attribute?.[1]).toContain("&#39;");
    // Decoded, it is still the name the server sent — escaping must not
    // corrupt the value, only the delimiter hazard.
    expect(JSON.parse(decodeEntities(attribute?.[1] ?? ""))[0].name).toBe("O'Reilly");
  });
});

/** Undo the entity escaping the engine applies, as a browser would. */
function decodeEntities(value: string): string {
  return (
    value
      .replaceAll("&#34;", '"')
      .replaceAll("&#39;", "'")
      .replaceAll("&lt;", "<")
      .replaceAll("&gt;", ">")
      // Unescape &amp; last: decoding it first could turn "&amp;lt;" into "<"
      // by re-interpreting the revealed "&" as the start of another entity.
      .replaceAll("&amp;", "&")
  );
}

describe("provider error renders in the alert", () => {
  const render = async (errors: unknown) => {
    const engine = await createLiquidEngine({
      locale: withAlertTexts(["error.sso_cancelled", "error.invalid_credentials"]),
    });
    return engine.renderFileSync(TEMPLATE_NAMES.default, {
      step: { name: "identifier", type: "identifier", texts: { title_key: "identifier.title" } },
      fields: [],
      actions: [],
      branding: {},
      loading: false,
      errors,
      gates: {},
      sso_providers: [],
      messages: [],
      identity: null,
    });
  };

  it("shows the provider description and a styled link, escaping both", async () => {
    const out = await render([
      {
        text_key: "error.sso_cancelled",
        code: "access_denied",
        detail: "Cancelled at O'Reilly.",
        uri: "https://provider.example/e?x=1&y=2",
      },
    ]);
    // Slots on `<zl-alert>`, not markup the templates style themselves: the
    // atom owns the spacing and the muted colour, so a tenant template gets
    // both without copying them.
    expect(out).toContain('slot="detail"');
    expect(out).toContain("Cancelled at O&#39;Reilly.");
    expect(out).toContain('slot="link"');
    // The href is attribute-escaped, not raw browser-blue markup.
    expect(out).toContain("https://provider.example/e?x=1&amp;y=2");
  });

  it("renders neither row when the error carries no detail or uri", async () => {
    const out = await render([{ text_key: "error.invalid_credentials" }]);
    expect(out).not.toContain('slot="detail"');
    expect(out).not.toContain('slot="link"');
  });
});

/**
 * Pure-function matrix for localising the server's `step.error` validation
 * keys (`error.<field>_<rule>`, "; "-joined — see
 * `FlowFieldValidationErrors.StepError()` in
 * `internal/domain/flow_field_resolver.go`).
 */
describe("localiseFlowErrorKeys", () => {
  const ctx = { locale: fullLocale, stepName: "register" };

  it("passes catalog-known field-specific keys through as text keys, tagged with their field", () => {
    expect(localiseFlowErrorKeys("error.email_required", ctx)).toEqual([
      { field: "email", text_key: "error.email_required" },
    ]);
    // The server spells format violations `_invalid` — the catalog's
    // existing convention, which fieldErrorKeys routes inline.
    expect(localiseFlowErrorKeys("error.email_invalid", ctx)).toEqual([
      { field: "email", text_key: "error.email_invalid" },
    ]);
    expect(localiseFlowErrorKeys("error.password_required", ctx)).toEqual([
      { field: "password", text_key: "error.password_required" },
    ]);
  });

  it("falls back to a localised generic message with the step's field label", () => {
    // No `error.email_min_length` key exists; the label comes from
    // `register.field.email` when present, else the humanised name.
    const result = localiseFlowErrorKeys("error.email_min_length", {
      locale: { ...fullLocale, "register.field.email": "Work email" },
      stepName: "register",
    });
    expect(result).toEqual([{ message: "Work email is too short." }]);
  });

  it("humanises unknown field names (camelCase, snake_case, x-auth-methods#…)", () => {
    expect(localiseFlowErrorKeys("error.givenName_required", ctx)).toEqual([
      { message: "Given name is required." },
    ]);
    expect(localiseFlowErrorKeys("error.date_of_birth_invalid", ctx)).toEqual([
      { message: "Please enter a valid date of birth." },
    ]);
    expect(localiseFlowErrorKeys("error.x-auth-methods#password_min_length", ctx)).toEqual([
      { message: "Password is too short." },
    ]);
  });

  it("names the bound a length error's field carries", () => {
    const validations = { "x-auth-methods#password": { min_length: 12, max_length: 64 } };
    expect(
      localiseFlowErrorKeys("error.x-auth-methods#password_min_length", { ...ctx, validations }),
    ).toEqual([{ message: "Password must be at least 12 characters." }]);
    expect(
      localiseFlowErrorKeys("error.x-auth-methods#password_max_length", { ...ctx, validations }),
    ).toEqual([{ message: "Password must be at most 64 characters." }]);
  });

  it("says singular when the bound is one, in a language whose plural rules do", () => {
    const validations = { "x-auth-methods#password": { min_length: 1 } };
    expect(
      localiseFlowErrorKeys("error.x-auth-methods#password_min_length", {
        ...ctx,
        language: "en",
        validations,
      }),
    ).toEqual([{ message: "Password must be at least 1 character." }]);
  });

  it("keeps the plural wording for any bound but one", () => {
    const validations = { "x-auth-methods#password": { min_length: 2 } };
    expect(
      localiseFlowErrorKeys("error.x-auth-methods#password_min_length", {
        ...ctx,
        language: "en",
        validations,
      }),
    ).toEqual([{ message: "Password must be at least 2 characters." }]);
  });

  it("falls back to the host's rules for a malformed language tag instead of throwing", () => {
    const validations = { "x-auth-methods#password": { min_length: 1 } };
    expect(
      localiseFlowErrorKeys("error.x-auth-methods#password_min_length", {
        ...ctx,
        language: "en_US",
        validations,
      }),
    ).toEqual([{ message: "Password must be at least 1 character." }]);
  });

  it("upper-cases the sentence's first letter in the language's rules", () => {
    expect(localiseFlowErrorKeys("error.isim_required", { ...ctx, language: "tr" })).toEqual([
      { message: "İsim is required." },
    ]);
  });

  it("keeps the generic length message when the field carries no such bound", () => {
    // A max_length bound does not name a min_length violation.
    const validations = { "x-auth-methods#password": { max_length: 64 } };
    expect(
      localiseFlowErrorKeys("error.x-auth-methods#password_min_length", { ...ctx, validations }),
    ).toEqual([{ message: "Password is too short." }]);
    expect(
      localiseFlowErrorKeys("error.x-auth-methods#password_min_length", {
        ...ctx,
        validations: {},
      }),
    ).toEqual([{ message: "Password is too short." }]);
  });

  it("covers every rule suffix's generic fallback, including unknown_field", () => {
    expect(localiseFlowErrorKeys("error.nickname_max_length", ctx)).toEqual([
      { message: "Nickname is too long." },
    ]);
    expect(localiseFlowErrorKeys("error.nickname_unknown_field", ctx)).toEqual([
      { message: "Please check nickname." },
    ]);
  });

  it("splits '; '-joined violations into one error per key", () => {
    const result = localiseFlowErrorKeys("error.email_invalid; error.password_min_length", {
      locale: { ...fullLocale, "register.field.password": "Password" },
      stepName: "register",
    });
    expect(result).toEqual([
      { field: "email", text_key: "error.email_invalid" },
      { message: "Password is too short." },
    ]);
  });

  it("passes non-validation error keys through for the template's key lookups", () => {
    // `error.sign_in_server` localises via its `.title`/`.body` sub-keys
    // in the alert filters; no rule suffix must not mean a lost error.
    expect(localiseFlowErrorKeys("error.sign_in_server", ctx)).toEqual([
      { text_key: "error.sign_in_server" },
    ]);
  });

  it("localises the engine's credential rejections via the catalog", () => {
    // SubmitPassword / SubmitPasskey rejections re-render the step with
    // these catalog keys (flow_state_machine.go) — invalid_credentials
    // routes inline to the password field via fieldErrorKeys; passkey_invalid
    // has no field mapping, so it stays a form-level (banner) text key.
    expect(localiseFlowErrorKeys("error.invalid_credentials", ctx)).toEqual([
      { field: "password", text_key: "error.invalid_credentials" },
    ]);
    expect(localiseFlowErrorKeys("error.passkey_invalid", ctx)).toEqual([
      { text_key: "error.passkey_invalid" },
    ]);
  });

  it("returns null for anything that is not an error.* key payload", () => {
    // Any other payload stays verbatim with the caller.
    expect(localiseFlowErrorKeys("not_a_key", ctx)).toBeNull();
    expect(localiseFlowErrorKeys("", ctx)).toBeNull();
    // A single non-key segment rejects the whole payload.
    expect(localiseFlowErrorKeys("error.email_required; not_a_key", ctx)).toBeNull();
  });

  it("survives a locale without the generic keys via the hardcoded fallback", () => {
    const result = localiseFlowErrorKeys("error.nickname_required", {
      locale: {},
      stepName: "register",
    });
    expect(result).toEqual([{ message: "Please check nickname." }]);
  });

  it("downgrades inline-routed keys to a banner message when the step lacks the field", () => {
    // fieldErrorKeys routes error.email_* inline to the email field, and
    // formLevelError suppresses their banner. On a step without an email
    // field the inline outlet doesn't exist — without the downgrade the
    // error would render nowhere.
    // The label resolves through the step's catalog entry
    // (`register.field.email` → "Email"), not the bare field name.
    expect(localiseFlowErrorKeys("error.email_required", { ...ctx, fields: ["password"] })).toEqual(
      [{ message: "Email is required." }],
    );
    // Inline key without a recognised rule suffix: its catalog copy
    // becomes the banner message verbatim.
    expect(localiseFlowErrorKeys("error.email_exists", { ...ctx, fields: ["password"] })).toEqual([
      { message: "An account with this email already exists." },
    ]);
    // Hidden invite fields have no inline outlet; the orchestrator omits them
    // from `fields` so a missing token surfaces as a form-level alert.
    expect(
      localiseFlowErrorKeys("error.x-auth-methods#invitation_required", {
        ...ctx,
        fields: [],
      }),
    ).toEqual([{ message: "Invitation is required." }]);
  });

  it("keeps inline routing when the step carries the field", () => {
    expect(
      localiseFlowErrorKeys("error.email_required", { ...ctx, fields: ["email", "password"] }),
    ).toEqual([{ field: "email", text_key: "error.email_required" }]);
    // Without a fields list (pure lookups) the check is skipped entirely.
    expect(localiseFlowErrorKeys("error.email_required", ctx)).toEqual([
      { field: "email", text_key: "error.email_required" },
    ]);
  });

  it("routes the password credential errors onto a sign-in method's pointer field", () => {
    // The server keys the password field by its schema pointer, so a step
    // has `x-auth-methods#password`, never a plain `password`.
    for (const key of ["error.invalid_credentials", "error.password_required"]) {
      expect(localiseFlowErrorKeys(key, { ...ctx, fields: ["x-auth-methods#password"] })).toEqual([
        { field: "x-auth-methods#password", text_key: key },
      ]);
    }
  });

  it("routes a generic (non-catalog) field error inline when the step renders that field", () => {
    // `error.<field>_<rule>` for a schema field the step shows: the pre-localised
    // message is tagged with its field so the template renders it inline under
    // the control (the select/checkbox/text field) instead of the banner.
    expect(
      localiseFlowErrorKeys("error.country_required", {
        ...ctx,
        fields: ["email", "country"],
      }),
    ).toEqual([{ field: "country", message: "Country is required." }]);
    // A rule-suffixed key without a catalog entry, label from the step catalog.
    expect(
      localiseFlowErrorKeys("error.email_min_length", {
        locale: { ...fullLocale, "register.field.email": "Work email" },
        stepName: "register",
        fields: ["email"],
      }),
    ).toEqual([{ field: "email", message: "Work email is too short." }]);
    // The same key with the field absent stays a fieldless banner message.
    expect(localiseFlowErrorKeys("error.country_required", { ...ctx, fields: ["email"] })).toEqual([
      { message: "Country is required." },
    ]);
  });
});
